package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ibs-next/backend/internal/models"
)

// UserImportRequest represents a TXT/CSV bulk user import request (IBSng-compatible).
type UserImportRequest struct {
	Content             string `json:"content"`
	Delimiter           string `json:"delimiter"`             // auto, comma, semicolon, colon, tab, space
	GroupID             string `json:"group_id"`              // default group for imported users
	ConflictMode        string `json:"conflict_mode"`         // skip | overwrite
	DefaultPasswordMode string `json:"default_password_mode"` // random_digits | same_as_username | fixed
	FixedPassword       string `json:"fixed_password"`
	Comment             string `json:"comment"`
	DryRun              bool   `json:"dry_run"`
}

type parsedImportRow struct {
	Line            int
	Username        string
	Password        string
	GroupName       string
	FullName        string
	Phone           string
	Email           string
	Comment         string
	StaticIP        string
	MACBinding      string
	Status          string
	TrafficGB       float64
	MonthlyGB       float64
	SimultaneousUse int
	ExpiresAt       *time.Time
}

type ImportPreviewItem struct {
	Line      int    `json:"line"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	GroupName string `json:"group_name,omitempty"`
	FullName  string `json:"full_name,omitempty"`
	Phone     string `json:"phone,omitempty"`
	Action    string `json:"action"` // create | update | skip | error
	Reason    string `json:"reason,omitempty"`
}

type UserImportReport struct {
	DryRun      bool                 `json:"dry_run"`
	TotalRows   int                  `json:"total_rows"`
	Created     int                  `json:"created"`
	Updated     int                  `json:"updated"`
	Skipped     int                  `json:"skipped"`
	ErrorCount  int                  `json:"error_count"`
	Errors      []string             `json:"errors,omitempty"`
	Preview     []ImportPreviewItem  `json:"preview,omitempty"`
	CreatedList []CreatedAccountItem `json:"created_list,omitempty"`
	SaveID      string               `json:"save_id,omitempty"`
}

// handleImportUsers parses TXT or CSV user lists (supporting comma, semicolon, colon, tab, space,
// optional CSV header rows, and IBSng username/password pairs) and bulk-imports them into IBSx.
func (s *Server) handleImportUsers(w http.ResponseWriter, r *http.Request) {
	var req UserImportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON payload")
		return
	}
	raw := strings.TrimSpace(strings.TrimPrefix(req.Content, "\uFEFF"))
	if raw == "" {
		writeErr(w, http.StatusBadRequest, "محتوای فایل TXT یا CSV خالی است")
		return
	}
	if req.ConflictMode != "overwrite" {
		req.ConflictMode = "skip"
	}
	if req.DefaultPasswordMode == "" {
		req.DefaultPasswordMode = "random_digits"
	}

	rows, parseErrs := parseBulkUserText(raw, req.Delimiter)
	if len(rows) == 0 {
		msg := "هیچ ردیف کاربری معتبری در فایل یافت نشد"
		if len(parseErrs) > 0 {
			msg = parseErrs[0]
		}
		writeErr(w, http.StatusBadRequest, msg)
		return
	}
	if len(rows) > 5000 {
		writeErr(w, http.StatusBadRequest, "حداکثر ۵۰۰۰ کاربر در هر فایل قابل ایمپورت است")
		return
	}

	// Build group lookup maps (by ID and lowercase Name)
	allGroups, _ := s.Store.ListGroups(r.Context())
	groupByID := make(map[string]*models.UserGroup, len(allGroups))
	groupByName := make(map[string]*models.UserGroup, len(allGroups))
	for _, g := range allGroups {
		groupByID[g.ID] = g
		groupByName[strings.ToLower(strings.TrimSpace(g.Name))] = g
	}

	var defaultGrp *models.UserGroup
	if strings.TrimSpace(req.GroupID) != "" {
		defaultGrp = groupByID[strings.TrimSpace(req.GroupID)]
	}

	// Pre-scan to evaluate actions (create / update / skip / error) and reseller quotas
	report := UserImportReport{
		DryRun:    req.DryRun,
		TotalRows: len(rows),
		Errors:    append([]string{}, parseErrs...),
	}
	report.ErrorCount = len(parseErrs)

	seenInFile := make(map[string]bool, len(rows))
	type resolvedOp struct {
		row      parsedImportRow
		existing *models.User
		grp      *models.UserGroup
		action   string // create | update | skip | error
		reason   string
		password string
	}
	ops := make([]resolvedOp, 0, len(rows))
	createCount := 0
	var totalResellerCost float64

	for _, row := range rows {
		uname := strings.TrimSpace(row.Username)
		if uname == "" {
			report.ErrorCount++
			if len(report.Errors) < 50 {
				report.Errors = append(report.Errors, fmt.Sprintf("خط %d: نام کاربری خالی است", row.Line))
			}
			continue
		}
		lowerU := strings.ToLower(uname)
		if seenInFile[lowerU] {
			report.Skipped++
			ops = append(ops, resolvedOp{row: row, action: "skip", reason: "تکراری در فایل"})
			continue
		}
		seenInFile[lowerU] = true

		grp := defaultGrp
		if row.GroupName != "" {
			if g, ok := groupByName[strings.ToLower(strings.TrimSpace(row.GroupName))]; ok {
				grp = g
			}
		}

		pass := strings.TrimSpace(row.Password)
		if pass == "" {
			switch req.DefaultPasswordMode {
			case "fixed":
				pass = req.FixedPassword
				if pass == "" {
					pass = "123456"
				}
			case "same_as_username":
				pass = uname
			default:
				pass = randomFromCharset("0123456789", 6)
			}
		}

		ex, err := s.Store.GetUserByUsername(r.Context(), uname)
		if err == nil && ex != nil {
			if req.ConflictMode == "overwrite" {
				if !canAccessUser(r, ex) {
					report.Skipped++
					ops = append(ops, resolvedOp{row: row, grp: grp, action: "skip", reason: "عدم دسترسی نماینده به کاربر موجود", password: pass})
					continue
				}
				ops = append(ops, resolvedOp{row: row, existing: ex, grp: grp, action: "update", password: pass})
			} else {
				report.Skipped++
				ops = append(ops, resolvedOp{row: row, existing: ex, grp: grp, action: "skip", reason: "نام کاربری تکراری", password: pass})
			}
			continue
		}

		createCount++
		if grp != nil && grp.Price > 0 {
			totalResellerCost += grp.Price
		}
		ops = append(ops, resolvedOp{row: row, grp: grp, action: "create", password: pass})
	}

	// Build preview sample (first 30 rows)
	for i, op := range ops {
		if i >= 30 {
			break
		}
		gName := ""
		if op.grp != nil {
			gName = op.grp.Name
		}
		report.Preview = append(report.Preview, ImportPreviewItem{
			Line:      op.row.Line,
			Username:  op.row.Username,
			Password:  op.password,
			GroupName: gName,
			FullName:  op.row.FullName,
			Phone:     op.row.Phone,
			Action:    op.action,
			Reason:    op.reason,
		})
	}

	if req.DryRun {
		for _, op := range ops {
			switch op.action {
			case "create":
				report.Created++
			case "update":
				report.Updated++
			}
		}
		writeJSON(w, http.StatusOK, report)
		return
	}

	// Check reseller quota & balance before creating users
	var defaultGrpID *string
	if defaultGrp != nil {
		defaultGrpID = &defaultGrp.ID
	}
	if createCount > 0 {
		if err := s.checkResellerGroupAndQuota(r.Context(), r, defaultGrpID, createCount); err != nil {
			writeErr(w, http.StatusForbidden, err.Error())
			return
		}
		if totalResellerCost > 0 {
			if err := s.chargeReseller(r.Context(), r, totalResellerCost, "bulk_import_users", fmt.Sprintf("ورود گروهی %d کاربر از TXT/CSV", createCount)); err != nil {
				writeErr(w, http.StatusPaymentRequired, err.Error())
				return
			}
		}
	}

	claims := getClaims(r)
	saveGroupName := ""
	if defaultGrp != nil {
		saveGroupName = defaultGrp.Name
	}
	save := &models.AddUserSave{
		AdminID:       claims.AdminID,
		AdminUsername: claims.Username,
		GroupID:       defaultGrpID,
		GroupName:     saveGroupName,
		Comment:       strings.TrimSpace("TXT/CSV Import " + req.Comment),
	}

	for _, op := range ops {
		switch op.action {
		case "create":
			var gidPtr *string
			if op.grp != nil {
				id := op.grp.ID
				gidPtr = &id
			}
			status := strings.ToLower(strings.TrimSpace(op.row.Status))
			if status != "active" && status != "disabled" && status != "expired" && status != "locked" {
				status = "active"
			}
			trafficMode := "inherit"
			var totalBytes, monthlyBytes int64
			if op.row.TotalTrafficGB() > 0 && op.row.MonthlyGB > 0 {
				trafficMode = "monthly_and_total"
				totalBytes = int64(op.row.TotalTrafficGB() * 1024 * 1024 * 1024)
				monthlyBytes = int64(op.row.MonthlyGB * 1024 * 1024 * 1024)
			} else if op.row.TotalTrafficGB() > 0 {
				trafficMode = "total"
				totalBytes = int64(op.row.TotalTrafficGB() * 1024 * 1024 * 1024)
			} else if op.row.MonthlyGB > 0 {
				trafficMode = "monthly"
				monthlyBytes = int64(op.row.MonthlyGB * 1024 * 1024 * 1024)
			}

			var simPtr *int
			if op.row.SimultaneousUse > 0 {
				v := op.row.SimultaneousUse
				simPtr = &v
			}
			comment := op.row.Comment
			if comment == "" {
				comment = req.Comment
			}

			u := &models.User{
				Username:                 strings.TrimSpace(op.row.Username),
				PasswordPlain:            op.password,
				FullName:                 op.row.FullName,
				Email:                    op.row.Email,
				Phone:                    op.row.Phone,
				GroupID:                  gidPtr,
				OwnerAdminID:             &claims.AdminID,
				Status:                   status,
				TrafficMode:              trafficMode,
				TrafficLimitBytes:        totalBytes,
				MonthlyTrafficLimitBytes: monthlyBytes,
				ExpiresAt:                op.row.ExpiresAt,
				SimultaneousUse:          simPtr,
				StaticIP:                 op.row.StaticIP,
				MACBinding:               op.row.MACBinding,
				Comment:                  comment,
			}
			if op.grp != nil && op.grp.Price > 0 {
				u.CreditBalance = op.grp.Price
			}
			if err := s.Store.CreateUser(r.Context(), u); err != nil {
				report.ErrorCount++
				if len(report.Errors) < 50 {
					report.Errors = append(report.Errors, fmt.Sprintf("خط %d (%s): %v", op.row.Line, u.Username, err))
				}
				continue
			}
			if s.XUI != nil && op.grp != nil && op.grp.XUIPanelID != nil && *op.grp.XUIPanelID != "" && op.grp.XUIInboundID > 0 {
				_ = s.XUI.ProvisionUser(r.Context(), u, op.grp, *op.grp.XUIPanelID, op.grp.XUIInboundID)
			}
			report.Created++
			save.Details = append(save.Details, models.AddUserSaveDetail{
				UserID:        u.ID,
				Username:      u.Username,
				PasswordPlain: u.PasswordPlain,
			})
			report.CreatedList = append(report.CreatedList, CreatedAccountItem{
				UserID:        u.ID,
				Username:      u.Username,
				PasswordPlain: u.PasswordPlain,
				XUIShareLink:  u.XUIShareLink,
				XUISubURL:     u.XUISubURL,
			})

		case "update":
			u := op.existing
			if strings.TrimSpace(op.row.Password) != "" {
				u.PasswordPlain = op.password
			}
			if op.grp != nil {
				id := op.grp.ID
				u.GroupID = &id
			}
			if op.row.FullName != "" {
				u.FullName = op.row.FullName
			}
			if op.row.Phone != "" {
				u.Phone = op.row.Phone
			}
			if op.row.Email != "" {
				u.Email = op.row.Email
			}
			if op.row.Comment != "" {
				u.Comment = op.row.Comment
			}
			if op.row.StaticIP != "" {
				u.StaticIP = op.row.StaticIP
			}
			if op.row.MACBinding != "" {
				u.MACBinding = op.row.MACBinding
			}
			if op.row.ExpiresAt != nil {
				u.ExpiresAt = op.row.ExpiresAt
			}
			if err := s.Store.UpdateUser(r.Context(), u); err != nil {
				report.ErrorCount++
				if len(report.Errors) < 50 {
					report.Errors = append(report.Errors, fmt.Sprintf("خط %d (%s): %v", op.row.Line, u.Username, err))
				}
				continue
			}
			report.Updated++
		}
	}

	if len(save.Details) > 0 {
		save.UserCount = len(save.Details)
		if err := s.Store.CreateAddUserSave(r.Context(), save); err == nil {
			report.SaveID = save.ID
		}
	}

	s.audit(r, "import_users_csv_txt", "users", save.ID, map[string]string{
		"created": strconv.Itoa(report.Created),
		"updated": strconv.Itoa(report.Updated),
		"skipped": strconv.Itoa(report.Skipped),
	})

	writeJSON(w, http.StatusOK, report)
}

func (r parsedImportRow) TotalTrafficGB() float64 { return r.TrafficGB }

func parseBulkUserText(raw, delimMode string) ([]parsedImportRow, []string) {
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	// Find first non-empty, non-comment line to detect delimiter & optional header
	firstIdx := -1
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		firstIdx = i
		break
	}
	if firstIdx < 0 {
		return nil, []string{"فایل خالی است"}
	}

	sep := detectDelimiter(lines[firstIdx], delimMode)
	firstCols := splitImportLine(lines[firstIdx], sep)
	headerMap := detectHeaderMap(firstCols)

	startIdx := firstIdx
	if len(headerMap) > 0 {
		startIdx = firstIdx + 1
	}

	var out []parsedImportRow
	var errs []string
	for i := startIdx; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		cols := splitImportLine(trimmed, sep)
		if len(cols) == 0 {
			continue
		}
		row := parsedImportRow{Line: i + 1}
		if len(headerMap) > 0 {
			get := func(keys ...string) string {
				for _, k := range keys {
					if idx, ok := headerMap[k]; ok && idx < len(cols) {
						return strings.TrimSpace(cols[idx])
					}
				}
				return ""
			}
			row.Username = get("username", "user", "login", "نام کاربری")
			row.Password = get("password", "pass", "password_plain", "رمز عبور", "رمز")
			row.GroupName = get("group", "group_name", "plan", "گروه")
			row.FullName = get("full_name", "name", "fullname", "نام")
			row.Phone = get("phone", "mobile", "tel", "موبایل", "تلفن")
			row.Email = get("email", "mail", "ایمیل")
			row.Comment = get("comment", "note", "description", "توضیحات")
			row.StaticIP = get("static_ip", "ip")
			row.MACBinding = get("mac", "mac_binding")
			row.Status = get("status", "وضعیت")
			if v := get("traffic_gb", "total_gb", "limit_gb", "حجم"); v != "" {
				row.TrafficGB, _ = strconv.ParseFloat(v, 64)
			}
			if v := get("monthly_gb", "حجم ماهانه"); v != "" {
				row.MonthlyGB, _ = strconv.ParseFloat(v, 64)
			}
			if v := get("simultaneous_use", "multi_login", "max_sessions"); v != "" {
				row.SimultaneousUse, _ = strconv.Atoi(v)
			}
			if v := get("expires_at", "expire", "expiry", "انقضا"); v != "" {
				row.ExpiresAt = parseFlexibleDate(v)
			}
		} else {
			// Positional TXT/CSV: username, password, [full_name], [phone], [comment]
			row.Username = strings.TrimSpace(cols[0])
			if len(cols) >= 2 {
				row.Password = strings.TrimSpace(cols[1])
			}
			if len(cols) >= 3 {
				row.FullName = strings.TrimSpace(cols[2])
			}
			if len(cols) >= 4 {
				row.Phone = strings.TrimSpace(cols[3])
			}
			if len(cols) >= 5 {
				row.Comment = strings.TrimSpace(cols[4])
			}
		}

		if row.Username == "" {
			errs = append(errs, fmt.Sprintf("خط %d: نام کاربری نامعتبر یا خالی", i+1))
			continue
		}
		out = append(out, row)
	}
	return out, errs
}

func detectDelimiter(sample, mode string) rune {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "comma":
		return ','
	case "semicolon":
		return ';'
	case "colon":
		return ':'
	case "tab":
		return '\t'
	case "space":
		return ' '
	}
	// Auto-detect based on first non-comment line
	switch {
	case strings.Contains(sample, ","):
		return ','
	case strings.Contains(sample, ";"):
		return ';'
	case strings.Contains(sample, "\t"):
		return '\t'
	case strings.Contains(sample, ":"):
		return ':'
	default:
		return ' '
	}
}

func splitImportLine(line string, sep rune) []string {
	if sep == ' ' {
		return strings.Fields(line)
	}
	r := csv.NewReader(strings.NewReader(line))
	r.Comma = sep
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	rec, err := r.Read()
	if err != nil {
		return strings.Split(line, string(sep))
	}
	return rec
}

func detectHeaderMap(cols []string) map[string]int {
	known := map[string]bool{
		"username": true, "user": true, "login": true, "نام کاربری": true,
		"password": true, "pass": true, "password_plain": true, "رمز عبور": true, "رمز": true,
		"group": true, "group_name": true, "plan": true, "گروه": true,
		"full_name": true, "name": true, "fullname": true, "نام": true,
		"phone": true, "mobile": true, "tel": true, "موبایل": true,
		"email": true, "comment": true, "note": true, "status": true,
		"traffic_gb": true, "total_gb": true, "monthly_gb": true, "expires_at": true, "expire": true,
	}
	m := make(map[string]int)
	matches := 0
	for i, c := range cols {
		k := strings.ToLower(strings.TrimSpace(c))
		if known[k] {
			matches++
		}
		m[k] = i
	}
	if matches >= 1 && (m["username"] >= 0 && (known[strings.ToLower(strings.TrimSpace(cols[0]))])) {
		return m
	}
	return nil
}

func parseFlexibleDate(s string) *time.Time {
	s = strings.TrimSpace(s)
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	return nil
}
