package ibsngimport

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/store"
	"golang.org/x/crypto/bcrypt"
)

// Options controls IBSng dump restore behavior.
type Options struct {
	DryRun        bool   `json:"dry_run"`
	ConflictMode  string `json:"conflict_mode"` // "skip" or "overwrite"
	ImportCDRs    bool   `json:"import_cdrs"`
	MaxCDRs       int    `json:"max_cdrs"`
	DefaultSecret string `json:"default_secret"`
}

// Report summarizes what was detected in the IBSng dump and what was imported.
type Report struct {
	DryRun          bool     `json:"dry_run"`
	FormatDetected  string   `json:"format_detected"`
	AdminsFound     int      `json:"admins_found"`
	AdminsImported  int      `json:"admins_imported"`
	RASFound        int      `json:"ras_found"`
	RASImported     int      `json:"ras_imported"`
	IPPoolsFound    int      `json:"ip_pools_found"`
	IPPoolsImported int      `json:"ip_pools_imported"`
	ChargesFound    int      `json:"charges_found"`
	ChargesImported int      `json:"charges_imported"`
	GroupsFound     int      `json:"groups_found"`
	GroupsImported  int      `json:"groups_imported"`
	UsersFound      int      `json:"users_found"`
	UsersImported   int      `json:"users_imported"`
	UsersUpdated    int      `json:"users_updated"`
	UsersSkipped    int      `json:"users_skipped"`
	SavesFound      int      `json:"saves_found"`
	SavesImported   int      `json:"saves_imported"`
	CDRsFound       int      `json:"cdrs_found"`
	CDRsImported    int      `json:"cdrs_imported"`
	SampleGroups    []string `json:"sample_groups"`
	SampleUsers     []string `json:"sample_users"`
	Warnings        []string `json:"warnings"`
}

// ParsedDump holds normalized records extracted from a real IBSng PostgreSQL dump.
type ParsedDump struct {
	Format          string
	Admins          map[int]map[string]string
	RAS             map[int]map[string]string
	RASAttrs        map[int]map[string]string
	IPPools         map[int]map[string]string
	IPPoolIPs       map[int][]string
	Charges         map[int]map[string]string
	Groups          map[int]map[string]string
	GroupAttrs      map[int]map[string]string
	Users           map[int]map[string]string
	NormalUsers     map[int]map[string]string
	UserAttrs       map[int]map[string]string
	AddUserSaves    map[int]map[string]string
	AddUserSaveRows map[int][]map[string]string
	ConnectionLogs  []map[string]string
}

var (
	reCopyHeader   = regexp.MustCompile(`(?i)^COPY\s+(?:[a-z0-9_"]+\.)?"?([a-z0-9_]+)"?\s*\(([^)]+)\)\s+FROM\s+stdin;`)
	reInsertHeader = regexp.MustCompile(`(?i)^INSERT\s+INTO\s+(?:[a-z0-9_"]+\.)?"?([a-z0-9_]+)"?\s*\(([^)]+)\)\s+VALUES\s*\((.+)\);$`)
)

// RestoreFromReader reads a real IBSng PostgreSQL backup (.sql, .sql.gz, or pg_dump -Fc PGDMP),
// parses its tables, and imports them into the IBS-Next Repository.
func RestoreFromReader(ctx context.Context, repo store.Repository, r io.Reader, opts Options) (*Report, error) {
	rawBytes, err := io.ReadAll(io.LimitReader(r, 256*1024*1024)) // up to 256 MB dump
	if err != nil {
		return nil, fmt.Errorf("read dump: %w", err)
	}
	if len(rawBytes) == 0 {
		return nil, fmt.Errorf("empty dump file")
	}

	sqlBytes, format, err := normalizeToPlainSQL(ctx, rawBytes)
	if err != nil {
		return nil, err
	}

	parsed := parseSQLDump(bytes.NewReader(sqlBytes))
	parsed.Format = format

	if opts.ConflictMode == "" {
		opts.ConflictMode = "skip"
	}
	if opts.MaxCDRs <= 0 {
		opts.MaxCDRs = 5000
	}

	rep := &Report{
		DryRun:         opts.DryRun,
		FormatDetected: format,
		AdminsFound:    len(parsed.Admins),
		RASFound:       len(parsed.RAS),
		IPPoolsFound:   len(parsed.IPPools),
		ChargesFound:   len(parsed.Charges),
		GroupsFound:    len(parsed.Groups),
		UsersFound:     len(parsed.NormalUsers),
		SavesFound:     len(parsed.AddUserSaves),
		CDRsFound:      len(parsed.ConnectionLogs),
	}

	// Collect sample previews
	for _, g := range parsed.Groups {
		if len(rep.SampleGroups) < 10 && g["group_name"] != "" {
			rep.SampleGroups = append(rep.SampleGroups, g["group_name"])
		}
	}
	for _, nu := range parsed.NormalUsers {
		if len(rep.SampleUsers) < 10 && nu["normal_username"] != "" {
			rep.SampleUsers = append(rep.SampleUsers, nu["normal_username"])
		}
	}

	if opts.DryRun {
		return rep, nil
	}

	// Maps from legacy IBSng integer IDs to new IBS-Next UUIDs
	adminIDMap := make(map[int]string)
	poolIDMap := make(map[int]string)
	poolNameMap := make(map[string]string)
	chargeIDMap := make(map[int]string)
	groupIDMap := make(map[int]string)
	rasIDMap := make(map[int]string)
	userIDMap := make(map[int]string)

	// 1. Import Admins
	for legacyID, row := range parsed.Admins {
		uname := strings.TrimSpace(row["username"])
		if uname == "" {
			continue
		}
		if existing, err := repo.GetAdminByUsername(ctx, uname); err == nil {
			adminIDMap[legacyID] = existing.ID
			continue
		}
		pass := row["password"]
		if pass == "" {
			pass = "ChangeMe@123"
		}
		hash, _ := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.DefaultCost)
		role := "reseller"
		if strings.EqualFold(uname, "system") || strings.EqualFold(uname, "admin") || legacyID == 0 {
			role = "superadmin"
		}
		dep, _ := strconv.ParseFloat(row["deposit"], 64)
		lid := legacyID
		adm := &models.Admin{
			LegacyIBSngID:  &lid,
			Username:       uname,
			PasswordHash:   string(hash),
			FullName:       firstNonEmpty(row["name"], uname),
			Role:           role,
			DepositBalance: dep,
			Permissions:    []string{"users", "groups", "reports"},
			Comment:        row["comment"],
			IsActive:       true,
		}
		if err := repo.CreateAdmin(ctx, adm); err == nil {
			adminIDMap[legacyID] = adm.ID
			rep.AdminsImported++
		} else {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("admin %s: %v", uname, err))
		}
	}

	// 2. Import IP Pools
	existingPools, _ := repo.ListIPPools(ctx)
	for _, p := range existingPools {
		poolNameMap[strings.ToLower(p.Name)] = p.ID
	}
	for legacyID, row := range parsed.IPPools {
		name := strings.TrimSpace(row["ippool_name"])
		if name == "" {
			continue
		}
		if exID, ok := poolNameMap[strings.ToLower(name)]; ok {
			poolIDMap[legacyID] = exID
			continue
		}
		ips := parsed.IPPoolIPs[legacyID]
		startIP, endIP := "10.200.0.1", "10.200.0.254"
		if len(ips) > 0 {
			startIP = ips[0]
			endIP = ips[len(ips)-1]
		}
		lid := legacyID
		p := &models.IPPool{
			LegacyIBSngID: &lid,
			Name:          name,
			StartIP:       startIP,
			EndIP:         endIP,
			RASPoolName:   name,
			Description:   firstNonEmpty(row["ippool_comment"], "Imported from IBSng"),
		}
		if err := repo.CreateIPPool(ctx, p); err == nil {
			poolIDMap[legacyID] = p.ID
			poolNameMap[strings.ToLower(name)] = p.ID
			rep.IPPoolsImported++
		}
	}

	// 3. Import Charges
	for legacyID, row := range parsed.Charges {
		name := strings.TrimSpace(row["name"])
		if name == "" {
			continue
		}
		lid := legacyID
		cp := &models.ChargePlan{
			LegacyIBSngID:      &lid,
			Name:               name,
			PlanType:           "hybrid",
			ValidityDays:       30,
			ExpireMode:         "first_login",
			SimultaneousUse:    1,
			InterimIntervalSec: 60,
			Description:        firstNonEmpty(row["comment"], "Imported IBSng charge: "+row["charge_type"]),
			IsActive:           true,
		}
		if err := repo.CreatePlan(ctx, cp); err == nil {
			chargeIDMap[legacyID] = cp.ID
			rep.ChargesImported++
		}
	}

	// 4. Import RAS Devices
	for legacyID, row := range parsed.RAS {
		ip := strings.TrimSpace(row["ras_ip"])
		if ip == "" {
			continue
		}
		name := firstNonEmpty(strings.TrimSpace(row["ras_description"]), strings.TrimSpace(row["comment"]), fmt.Sprintf("IBSng-RAS-%d", legacyID))
		secret := firstNonEmpty(row["radius_secret"], opts.DefaultSecret, "testing123")
		vendor := mapIBSngRASType(row["ras_type"])
		active := row["active"] == "" || row["active"] == "t" || row["active"] == "true" || row["active"] == "1"
		lid := legacyID
		dev := &models.RASDevice{
			LegacyIBSngID:    &lid,
			Name:             name,
			IPAddress:        ip,
			NASIdentifier:    name,
			Vendor:           vendor,
			RadiusSecret:     secret,
			CoAPort:          3799,
			CoAEnabled:       true,
			APIPort:          8728,
			CustomAttributes: parsed.RASAttrs[legacyID],
			Description:      fmt.Sprintf("Imported from IBSng (%s)", row["ras_type"]),
			IsActive:         active,
		}
		if err := repo.CreateRAS(ctx, dev); err == nil {
			rasIDMap[legacyID] = dev.ID
			rep.RASImported++
		} else {
			if ex, fErr := repo.FindRASByIPOrNASID(ctx, ip, name); fErr == nil {
				rasIDMap[legacyID] = ex.ID
			}
		}
	}

	// 5. Import Groups + Group Attrs (preserving 1/3/6/12 months, monthly/total/unlimited traffic, multi_login, ippool!)
	for legacyID, row := range parsed.Groups {
		name := strings.TrimSpace(row["group_name"])
		if name == "" {
			continue
		}
		attrs := parsed.GroupAttrs[legacyID]
		if attrs == nil {
			attrs = map[string]string{}
		}
		durVal, durUnit := parseIBSngRelExp(attrs["rel_exp_date"], attrs["rel_exp_date_unit"], name)
		trafficMode, monthlyBytes, totalBytes := parseIBSngTraffic(attrs, name)
		downKbps, upKbps := parseIBSngSpeed(attrs)
		simUse := parseIntOr(attrs["multi_login"], 1)

		var poolID *string
		if pn := strings.TrimSpace(attrs["ippool"]); pn != "" {
			if pid, ok := poolNameMap[strings.ToLower(pn)]; ok {
				poolID = &pid
			}
		}
		var planID *string
		if cid, err := strconv.Atoi(strings.TrimSpace(attrs["normal_charge"])); err == nil {
			if pid, ok := chargeIDMap[cid]; ok {
				planID = &pid
			}
		}
		var ownerID *string
		if oid, err := strconv.Atoi(strings.TrimSpace(row["owner_id"])); err == nil {
			if aid, ok := adminIDMap[oid]; ok {
				ownerID = &aid
			}
		}

		if existing, err := repo.GetGroupByName(ctx, name); err == nil {
			groupIDMap[legacyID] = existing.ID
			if opts.ConflictMode == "overwrite" {
				existing.DurationValue = durVal
				existing.DurationUnit = durUnit
				existing.TrafficMode = trafficMode
				existing.MonthlyTrafficBytes = monthlyBytes
				existing.TotalTrafficBytes = totalBytes
				existing.DownloadKbps = downKbps
				existing.UploadKbps = upKbps
				existing.SimultaneousUse = &simUse
				existing.Attributes = attrs
				_ = repo.UpdateGroup(ctx, existing)
			}
			continue
		}

		lid := legacyID
		g := &models.UserGroup{
			LegacyIBSngID:       &lid,
			Name:                name,
			ChargePlanID:        planID,
			IPPoolID:            poolID,
			OwnerAdminID:        ownerID,
			DurationValue:       durVal,
			DurationUnit:        durUnit,
			ExpireMode:          "first_login",
			TrafficMode:         trafficMode,
			MonthlyTrafficBytes: monthlyBytes,
			TotalTrafficBytes:   totalBytes,
			DownloadKbps:        downKbps,
			UploadKbps:          upKbps,
			SimultaneousUse:     &simUse,
			InterimIntervalSec:  60,
			AllowedProtocols:    []string{"l2tp", "pptp", "sstp", "openvpn", "ocserv", "wireguard", "pppoe"},
			Attributes:          attrs,
			Description:         firstNonEmpty(row["comment"], "Imported from IBSng"),
		}
		if err := repo.CreateGroup(ctx, g); err == nil {
			groupIDMap[legacyID] = g.ID
			rep.GroupsImported++
		} else {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("group %s: %v", name, err))
		}
	}

	// 6. Import Users (`users` + `normal_users` + `user_attrs`)
	for legacyUserID, nu := range parsed.NormalUsers {
		uname := strings.TrimSpace(nu["normal_username"])
		pass := nu["normal_password"]
		if uname == "" {
			continue
		}
		uRow := parsed.Users[legacyUserID]
		uAttrs := parsed.UserAttrs[legacyUserID]
		if uAttrs == nil {
			uAttrs = map[string]string{}
		}

		var groupID *string
		var grp *models.UserGroup
		if uRow != nil {
			if gid, err := strconv.Atoi(strings.TrimSpace(uRow["group_id"])); err == nil {
				if newGID, ok := groupIDMap[gid]; ok {
					groupID = &newGID
					grp, _ = repo.GetGroup(ctx, newGID)
				}
			}
		}
		var ownerID *string
		if uRow != nil {
			if oid, err := strconv.Atoi(strings.TrimSpace(uRow["owner_id"])); err == nil {
				if aid, ok := adminIDMap[oid]; ok {
					ownerID = &aid
				}
			}
		}

		credit := 0.0
		if uRow != nil {
			credit, _ = strconv.ParseFloat(uRow["credit"], 64)
		}

		status := "active"
		lockReason := strings.TrimSpace(uAttrs["lock"])
		if lockReason != "" {
			status = "locked"
		}

		var firstLogin *time.Time
		if fl := parseIBSngTimestamp(uAttrs["first_login"]); fl != nil {
			firstLogin = fl
		}
		var expiresAt *time.Time
		if abs := parseIBSngTimestamp(uAttrs["abs_exp_date"]); abs != nil {
			expiresAt = abs
		}

		var relVal *int
		relUnit := ""
		if uAttrs["rel_exp_date"] != "" {
			v, u := parseIBSngRelExp(uAttrs["rel_exp_date"], uAttrs["rel_exp_date_unit"], "")
			if v > 0 {
				relVal = &v
				relUnit = u
			}
		}

		// Calculate exact expires_at if user already logged in under IBSng
		if expiresAt == nil && firstLogin != nil {
			if relVal != nil && *relVal > 0 {
				expiresAt = models.AddDuration(*firstLogin, *relVal, relUnit)
			} else if grp != nil && grp.DurationValue > 0 && grp.DurationUnit != "unlimited" {
				expiresAt = models.AddDuration(*firstLogin, grp.DurationValue, grp.DurationUnit)
			}
		}
		if status == "active" && expiresAt != nil && time.Now().After(*expiresAt) {
			status = "expired"
		}

		var simUse *int
		if ml := strings.TrimSpace(uAttrs["multi_login"]); ml != "" {
			if n, err := strconv.Atoi(ml); err == nil && n > 0 {
				simUse = &n
			}
		}

		trafficMode := "inherit"
		var totalLimit, monthlyLimit int64
		if uAttrs["monthly_traffic"] != "" || uAttrs["traffic_limit"] != "" {
			trafficMode, monthlyLimit, totalLimit = parseIBSngTraffic(uAttrs, "")
		}
		var usedBytes int64
		if tu := strings.TrimSpace(uAttrs["traffic_used"]); tu != "" {
			usedBytes = parseTrafficBytes(tu)
		}

		lid := legacyUserID
		newUser := &models.User{
			LegacyIBSngID:            &lid,
			Username:                 uname,
			PasswordPlain:            pass,
			FullName:                 firstNonEmpty(uAttrs["name"], uAttrs["first_name"]+" "+uAttrs["last_name"]),
			Email:                    uAttrs["email"],
			Phone:                    firstNonEmpty(uAttrs["phone"], uAttrs["cell_phone"]),
			GroupID:                  groupID,
			OwnerAdminID:             ownerID,
			Status:                   status,
			LockReason:               lockReason,
			CreditBalance:            credit,
			TrafficMode:              trafficMode,
			TrafficLimitBytes:        totalLimit,
			TrafficUsedBytes:         usedBytes,
			MonthlyTrafficLimitBytes: monthlyLimit,
			RelExpValue:              relVal,
			RelExpUnit:               relUnit,
			FirstLoginAt:             firstLogin,
			ExpiresAt:                expiresAt,
			SimultaneousUse:          simUse,
			StaticIP:                 strings.TrimSpace(uAttrs["assign_ip"]),
			MACBinding:               strings.TrimSpace(firstNonEmpty(uAttrs["limit_mac"], uAttrs["limit_station_ip"])),
			CustomAttributes:         uAttrs,
			Comment:                  strings.TrimSpace(uAttrs["comment"]),
		}
		if uRow != nil {
			if cd := parseIBSngTimestamp(uRow["creation_date"]); cd != nil {
				newUser.CreatedAt = *cd
			}
		}

		if existing, err := repo.GetUserByUsername(ctx, uname); err == nil {
			userIDMap[legacyUserID] = existing.ID
			if opts.ConflictMode == "overwrite" {
				newUser.ID = existing.ID
				if err := repo.UpdateUser(ctx, newUser); err == nil {
					rep.UsersUpdated++
				}
			} else {
				rep.UsersSkipped++
			}
			continue
		}

		if err := repo.CreateUser(ctx, newUser); err == nil {
			userIDMap[legacyUserID] = newUser.ID
			rep.UsersImported++
		} else {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("user %s: %v", uname, err))
		}
	}

	// 7. Import Add User Saves
	for legacySaveID, sRow := range parsed.AddUserSaves {
		rows := parsed.AddUserSaveRows[legacySaveID]
		if len(rows) == 0 {
			continue
		}
		lid := legacySaveID
		sv := &models.AddUserSave{
			LegacyIBSngID: &lid,
			AdminUsername: "ibsng-import",
			UserCount:     len(rows),
			Comment:       firstNonEmpty(sRow["comment"], "Imported from IBSng Add User Saves"),
		}
		if ct := parseIBSngTimestamp(sRow["add_date"]); ct != nil {
			sv.CreatedAt = *ct
		}
		for _, dr := range rows {
			sv.Details = append(sv.Details, models.AddUserSaveDetail{
				Username:      dr["username"],
				PasswordPlain: dr["password"],
			})
		}
		if err := repo.CreateAddUserSave(ctx, sv); err == nil {
			rep.SavesImported++
		}
	}

	// 8. Optionally Import Connection Logs (CDRs)
	if opts.ImportCDRs {
		for i, cRow := range parsed.ConnectionLogs {
			if i >= opts.MaxCDRs {
				break
			}
			uid, _ := strconv.Atoi(cRow["user_id"])
			uname := ""
			if nu := parsed.NormalUsers[uid]; nu != nil {
				uname = nu["normal_username"]
			}
			if uname == "" {
				uname = fmt.Sprintf("ibsng_%d", uid)
			}
			st := parseIBSngTimestamp(cRow["login_time"])
			et := parseIBSngTimestamp(cRow["logout_time"])
			if st == nil {
				now := time.Now()
				st = &now
			}
			if et == nil {
				et = st
			}
			dur := int64(et.Sub(*st).Seconds())
			if dur < 0 {
				dur = 0
			}
			cred, _ := strconv.ParseFloat(cRow["credit_used"], 64)
			inBytes, _ := strconv.ParseInt(cRow["bytes_in"], 10, 64)
			outBytes, _ := strconv.ParseInt(cRow["bytes_out"], 10, 64)
			cdr := &models.ConnectionLog{
				AcctSessionID:  "ibsng-" + cRow["connection_log_id"],
				AcctUniqueID:   "ibsng-" + cRow["connection_log_id"],
				UserID:         userIDMap[uid],
				Username:       uname,
				RASName:        "IBSng-Legacy",
				Protocol:       firstNonEmpty(strings.ToLower(cRow["service"]), "ppp"),
				StartedAt:      *st,
				StoppedAt:      *et,
				SessionTimeSec: dur,
				InputOctets:    inBytes,
				OutputOctets:   outBytes,
				TerminateCause: "IBSng-Migrated",
				CreditUsed:     cred,
			}
			if err := repo.AppendConnectionLog(ctx, cdr); err == nil {
				rep.CDRsImported++
			}
		}
	}

	return rep, nil
}

func normalizeToPlainSQL(ctx context.Context, raw []byte) ([]byte, string, error) {
	// 1. Check Gzip magic header (0x1f 0x8b)
	if len(raw) >= 2 && raw[0] == 0x1f && raw[1] == 0x8b {
		gz, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, "", fmt.Errorf("invalid gzip file: %w", err)
		}
		defer gz.Close()
		unpacked, err := io.ReadAll(io.LimitReader(gz, 512*1024*1024))
		if err != nil {
			return nil, "", fmt.Errorf("gunzip dump: %w", err)
		}
		// Check if the gzipped payload itself is a PGDMP custom archive
		if len(unpacked) >= 5 && string(unpacked[:5]) == "PGDMP" {
			sqlData, err := convertPGDMP(ctx, unpacked)
			return sqlData, "pg_dump custom (gzipped PGDMP)", err
		}
		return unpacked, "pg_dump plain SQL (gzipped)", nil
	}

	// 2. Check PostgreSQL custom dump archive ("PGDMP")
	if len(raw) >= 5 && string(raw[:5]) == "PGDMP" {
		sqlData, err := convertPGDMP(ctx, raw)
		return sqlData, "pg_dump custom archive (PGDMP)", err
	}

	// 3. Plain SQL text
	return raw, "pg_dump plain SQL", nil
}

func convertPGDMP(ctx context.Context, dump []byte) ([]byte, error) {
	pgRestore, err := exec.LookPath("pg_restore")
	if err != nil {
		return nil, fmt.Errorf("file is PostgreSQL custom binary format (PGDMP) but pg_restore is not installed; export with 'pg_dump IBSng > ibsng.sql' or run inside Docker")
	}
	cmd := exec.CommandContext(ctx, pgRestore, "--data-only", "--no-owner", "--no-privileges", "-f", "-")
	cmd.Stdin = bytes.NewReader(dump)
	var out, errBuf bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errBuf
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("pg_restore failed: %v (%s)", err, strings.TrimSpace(errBuf.String()))
	}
	return out.Bytes(), nil
}

func parseSQLDump(r io.Reader) *ParsedDump {
	d := &ParsedDump{
		Admins:          make(map[int]map[string]string),
		RAS:             make(map[int]map[string]string),
		RASAttrs:        make(map[int]map[string]string),
		IPPools:         make(map[int]map[string]string),
		IPPoolIPs:       make(map[int][]string),
		Charges:         make(map[int]map[string]string),
		Groups:          make(map[int]map[string]string),
		GroupAttrs:      make(map[int]map[string]string),
		Users:           make(map[int]map[string]string),
		NormalUsers:     make(map[int]map[string]string),
		UserAttrs:       make(map[int]map[string]string),
		AddUserSaves:    make(map[int]map[string]string),
		AddUserSaveRows: make(map[int][]map[string]string),
	}

	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)

	inCopy := false
	copyTable := ""
	var copyCols []string

	for sc.Scan() {
		line := sc.Text()

		if inCopy {
			if line == `\.` {
				inCopy = false
				copyTable = ""
				copyCols = nil
				continue
			}
			fields := strings.Split(line, "\t")
			row := make(map[string]string, len(copyCols))
			for i, col := range copyCols {
				if i < len(fields) {
					val := fields[i]
					if val == `\N` {
						val = ""
					} else {
						val = unescapePGCopy(val)
					}
					row[col] = val
				}
			}
			d.ingestRow(copyTable, row)
			continue
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "--") {
			continue
		}

		if m := reCopyHeader.FindStringSubmatch(trimmed); m != nil {
			copyTable = strings.ToLower(m[1])
			copyCols = splitCols(m[2])
			inCopy = true
			continue
		}

		if m := reInsertHeader.FindStringSubmatch(trimmed); m != nil {
			tbl := strings.ToLower(m[1])
			cols := splitCols(m[2])
			vals := splitSQLValues(m[3])
			row := make(map[string]string, len(cols))
			for i, col := range cols {
				if i < len(vals) {
					row[col] = vals[i]
				}
			}
			d.ingestRow(tbl, row)
		}
	}
	return d
}

func (d *ParsedDump) ingestRow(table string, row map[string]string) {
	switch table {
	case "admins":
		if id, err := strconv.Atoi(row["admin_id"]); err == nil {
			d.Admins[id] = row
		}
	case "ras":
		if id, err := strconv.Atoi(row["ras_id"]); err == nil {
			d.RAS[id] = row
		}
	case "ras_attrs":
		if id, err := strconv.Atoi(row["ras_id"]); err == nil {
			if d.RASAttrs[id] == nil {
				d.RASAttrs[id] = make(map[string]string)
			}
			d.RASAttrs[id][row["attr_name"]] = row["attr_value"]
		}
	case "ippool":
		if id, err := strconv.Atoi(row["ippool_id"]); err == nil {
			d.IPPools[id] = row
		}
	case "ippool_ips":
		if id, err := strconv.Atoi(row["ippool_id"]); err == nil && row["ip"] != "" {
			d.IPPoolIPs[id] = append(d.IPPoolIPs[id], row["ip"])
		}
	case "charges":
		if id, err := strconv.Atoi(row["charge_id"]); err == nil {
			d.Charges[id] = row
		}
	case "groups":
		if id, err := strconv.Atoi(row["group_id"]); err == nil {
			d.Groups[id] = row
		}
	case "group_attrs":
		if id, err := strconv.Atoi(row["group_id"]); err == nil {
			if d.GroupAttrs[id] == nil {
				d.GroupAttrs[id] = make(map[string]string)
			}
			d.GroupAttrs[id][row["attr_name"]] = row["attr_value"]
		}
	case "users":
		if id, err := strconv.Atoi(row["user_id"]); err == nil {
			d.Users[id] = row
		}
	case "normal_users":
		if id, err := strconv.Atoi(row["user_id"]); err == nil {
			d.NormalUsers[id] = row
		}
	case "user_attrs":
		if id, err := strconv.Atoi(row["user_id"]); err == nil {
			if d.UserAttrs[id] == nil {
				d.UserAttrs[id] = make(map[string]string)
			}
			d.UserAttrs[id][row["attr_name"]] = row["attr_value"]
		}
	case "add_user_saves":
		if id, err := strconv.Atoi(row["add_user_save_id"]); err == nil {
			d.AddUserSaves[id] = row
		}
	case "add_user_save_details":
		if id, err := strconv.Atoi(row["add_user_save_id"]); err == nil {
			d.AddUserSaveRows[id] = append(d.AddUserSaveRows[id], row)
		}
	case "connection_log":
		d.ConnectionLogs = append(d.ConnectionLogs, row)
	}
}

func splitCols(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.ToLower(strings.Trim(strings.TrimSpace(p), `"`)))
	}
	return out
}

func splitSQLValues(raw string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if inQuote {
			if ch == '\'' {
				if i+1 < len(raw) && raw[i+1] == '\'' {
					cur.WriteByte('\'')
					i++
				} else {
					inQuote = false
				}
			} else {
				cur.WriteByte(ch)
			}
			continue
		}
		if ch == '\'' {
			inQuote = true
			continue
		}
		if ch == ',' {
			v := strings.TrimSpace(cur.String())
			if strings.EqualFold(v, "NULL") {
				v = ""
			}
			out = append(out, v)
			cur.Reset()
			continue
		}
		cur.WriteByte(ch)
	}
	v := strings.TrimSpace(cur.String())
	if strings.EqualFold(v, "NULL") {
		v = ""
	}
	out = append(out, v)
	return out
}

func unescapePGCopy(s string) string {
	s = strings.ReplaceAll(s, `\t`, "\t")
	s = strings.ReplaceAll(s, `\n`, "\n")
	s = strings.ReplaceAll(s, `\r`, "\r")
	s = strings.ReplaceAll(s, `\\`, `\`)
	return s
}

func parseIBSngRelExp(valStr, unitStr, groupName string) (int, string) {
	valStr = strings.TrimSpace(valStr)
	unitStr = strings.ToLower(strings.TrimSpace(unitStr))
	if valStr != "" {
		// IBSng sometimes stores "3 Months" in one field or value in rel_exp_date & unit in rel_exp_date_unit
		parts := strings.Fields(valStr)
		if n, err := strconv.Atoi(parts[0]); err == nil && n > 0 {
			u := unitStr
			if len(parts) > 1 {
				u = strings.ToLower(parts[1])
			}
			switch {
			case strings.HasPrefix(u, "hour"):
				return n, "hours"
			case strings.HasPrefix(u, "day"):
				return n, "days"
			case strings.HasPrefix(u, "year"):
				return n, "years"
			default:
				return n, "months"
			}
		}
	}
	// Heuristic from group name (e.g. "3-Month", "12M", "6month")
	lower := strings.ToLower(groupName)
	for _, m := range []int{12, 6, 3, 1} {
		if strings.Contains(lower, fmt.Sprintf("%d-month", m)) ||
			strings.Contains(lower, fmt.Sprintf("%dmonth", m)) ||
			strings.Contains(lower, fmt.Sprintf("%d_month", m)) ||
			strings.Contains(lower, fmt.Sprintf("%dm", m)) {
			return m, "months"
		}
	}
	return 1, "months"
}

func parseIBSngTraffic(attrs map[string]string, groupName string) (mode string, monthlyBytes, totalBytes int64) {
	mStr := firstNonEmpty(attrs["monthly_traffic"], attrs["monthly_traffic_limit"], attrs["limit_monthly_traffic"])
	tStr := firstNonEmpty(attrs["traffic_limit"], attrs["total_traffic"], attrs["limit_traffic"])

	monthlyBytes = parseTrafficBytes(mStr)
	totalBytes = parseTrafficBytes(tStr)

	if monthlyBytes > 0 && totalBytes > 0 {
		return "monthly_and_total", monthlyBytes, totalBytes
	}
	if monthlyBytes > 0 {
		return "monthly", monthlyBytes, 0
	}
	if totalBytes > 0 {
		return "total", 0, totalBytes
	}

	// Infer from group name if e.g. "50GB-Monthly" or "100G"
	reGB := regexp.MustCompile(`(?i)(\d+)\s*g(?:b)?\b`)
	if m := reGB.FindStringSubmatch(groupName); m != nil {
		if gb, err := strconv.ParseInt(m[1], 10, 64); err == nil && gb > 0 {
			bytesVal := gb * 1024 * 1024 * 1024
			if strings.Contains(strings.ToLower(groupName), "month") && !strings.HasPrefix(strings.ToLower(groupName), "1-month") && !strings.HasPrefix(strings.ToLower(groupName), "1m") {
				return "monthly", bytesVal, 0
			}
			return "total", 0, bytesVal
		}
	}
	return "unlimited", 0, 0
}

func parseTrafficBytes(s string) int64 {
	s = strings.TrimSpace(strings.ToUpper(s))
	if s == "" || s == "0" {
		return 0
	}
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "GB"):
		mult = 1024 * 1024 * 1024
		s = strings.TrimSuffix(s, "GB")
	case strings.HasSuffix(s, "G"):
		mult = 1024 * 1024 * 1024
		s = strings.TrimSuffix(s, "G")
	case strings.HasSuffix(s, "MB"):
		mult = 1024 * 1024
		s = strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "M"):
		mult = 1024 * 1024
		s = strings.TrimSuffix(s, "M")
	case strings.HasSuffix(s, "KB"):
		mult = 1024
		s = strings.TrimSuffix(s, "KB")
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || f <= 0 {
		return 0
	}
	// IBSng stores small integers in traffic attributes sometimes in MB if < 100000 and no unit
	if mult == 1 && f < 100000 {
		return int64(f * 1024 * 1024)
	}
	return int64(f * float64(mult))
}

func parseIBSngSpeed(attrs map[string]string) (downKbps, upKbps int) {
	if rl := strings.TrimSpace(attrs["mikrotik_rate_limit"]); rl != "" {
		// e.g. "10M/20M" or "10240k/20480k"
		parts := strings.Split(strings.Fields(rl)[0], "/")
		if len(parts) == 2 {
			upKbps = parseKbps(parts[0])
			downKbps = parseKbps(parts[1])
			return
		}
	}
	downKbps = parseIntOr(attrs["download_kbps"], 0)
	upKbps = parseIntOr(attrs["upload_kbps"], 0)
	return
}

func parseKbps(s string) int {
	s = strings.ToLower(strings.TrimSpace(s))
	mult := 1
	if strings.HasSuffix(s, "m") {
		mult = 1024
		s = strings.TrimSuffix(s, "m")
	} else if strings.HasSuffix(s, "k") {
		s = strings.TrimSuffix(s, "k")
	}
	n, _ := strconv.Atoi(s)
	return n * mult
}

func mapIBSngRASType(t string) string {
	l := strings.ToLower(t)
	switch {
	case strings.Contains(l, "mikrotik"):
		return "mikrotik"
	case strings.Contains(l, "cisco"):
		return "cisco"
	case strings.Contains(l, "juniper"):
		return "juniper"
	case strings.Contains(l, "huawei"):
		return "huawei"
	case strings.Contains(l, "chilli"):
		return "coovachilli"
	case strings.Contains(l, "accel"):
		return "accel_ppp"
	case strings.Contains(l, "openvpn"):
		return "openvpn"
	case strings.Contains(l, "ocserv"):
		return "ocserv"
	case strings.Contains(l, "wireguard"):
		return "wireguard"
	default:
		return "generic"
	}
}

func parseIBSngTimestamp(s string) *time.Time {
	s = strings.TrimSpace(s)
	if s == "" || s == `\N` {
		return nil
	}
	// Unix epoch seconds (IBSng stores first_login as epoch float/int in some versions)
	if f, err := strconv.ParseFloat(s, 64); err == nil && f > 946684800 {
		t := time.Unix(int64(f), 0)
		return &t
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02 15:04:05.999999-07",
		"2006-01-02 15:04:05-07",
		"2006-01-02 15:04:05.999999",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, l := range layouts {
		if t, err := time.Parse(l, s); err == nil {
			return &t
		}
	}
	return nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func parseIntOr(s string, def int) int {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return def
	}
	return n
}
