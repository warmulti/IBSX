package api

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"strconv"
	"strings"

	"github.com/ibs-next/backend/internal/models"
)

// AccountPatternSpec defines IBSng Account Creator rules for single or batch user generation.
type AccountPatternSpec struct {
	Count int `json:"count"`

	// Username pattern
	UsernameMode   string `json:"username_mode"`   // sequential, random_digits, random_alpha, random_alnum, custom_mask
	UsernamePrefix string `json:"username_prefix"` // e.g. "vpn-"
	UsernameSuffix string `json:"username_suffix"` // e.g. "-vip"
	UsernameMask   string `json:"username_mask"`   // e.g. "pro-###-aa" (#=digit, a=lower, A=upper, *=alnum)
	UsernameLength int    `json:"username_length"` // digit/char length for random or zero-padding for sequential
	StartNumber    int    `json:"start_number"`    // starting sequence number when mode=sequential

	// Password pattern
	PasswordMode   string `json:"password_mode"`   // random_digits, random_alnum, random_alpha, random_strong, fixed, same_as_username, custom_mask
	PasswordPrefix string `json:"password_prefix"` // optional prefix
	PasswordMask   string `json:"password_mask"`   // e.g. "####-aa"
	PasswordLength int    `json:"password_length"` // default 6..8
	FixedPassword  string `json:"fixed_password"`

	// Legacy compatibility fields (older clients)
	Prefix      string `json:"prefix"`
	PasswordLen int    `json:"password_len"`

	// Account attributes
	GroupID       string  `json:"group_id"`
	CreditBalance float64 `json:"credit_balance"`
	Comment       string  `json:"comment"`
	FullName      string  `json:"full_name"`
	Phone         string  `json:"phone"`
}

func (p *AccountPatternSpec) normalize() {
	if p.UsernamePrefix == "" && p.Prefix != "" {
		p.UsernamePrefix = p.Prefix
	}
	if p.PasswordLength <= 0 && p.PasswordLen > 0 {
		p.PasswordLength = p.PasswordLen
	}
	if p.UsernameMode == "" {
		p.UsernameMode = "sequential"
	}
	if p.UsernameLength <= 0 {
		if p.UsernameMode == "sequential" {
			p.UsernameLength = 4
		} else {
			p.UsernameLength = 6
		}
	}
	if p.UsernameLength > 32 {
		p.UsernameLength = 32
	}
	if p.StartNumber <= 0 {
		p.StartNumber = 1001
	}
	if p.PasswordMode == "" {
		if p.FixedPassword != "" {
			p.PasswordMode = "fixed"
		} else {
			p.PasswordMode = "random_digits"
		}
	}
	if p.PasswordLength <= 0 {
		p.PasswordLength = 6
	}
	if p.PasswordLength > 32 {
		p.PasswordLength = 32
	}
}

// GenerateUsername creates a username for index i according to IBSng Account Creator rules.
func (p *AccountPatternSpec) GenerateUsername(i int) string {
	var body string
	switch strings.ToLower(p.UsernameMode) {
	case "sequential":
		num := p.StartNumber + i
		body = fmt.Sprintf("%0*d", p.UsernameLength, num)
	case "random_digits":
		body = randomFromCharset("0123456789", p.UsernameLength)
	case "random_alpha":
		body = randomFromCharset("abcdefghjkmnpqrstuvwxyz", p.UsernameLength)
	case "random_alnum":
		body = randomFromCharset("abcdefghjkmnpqrstuvwxyz23456789", p.UsernameLength)
	case "custom_mask":
		mask := p.UsernameMask
		if mask == "" {
			mask = "user-####"
		}
		return p.UsernamePrefix + expandPatternMask(mask) + p.UsernameSuffix
	default:
		body = fmt.Sprintf("%0*d", p.UsernameLength, p.StartNumber+i)
	}
	return p.UsernamePrefix + body + p.UsernameSuffix
}

// GeneratePassword creates a password according to the selected password pattern.
func (p *AccountPatternSpec) GeneratePassword(username string) string {
	switch strings.ToLower(p.PasswordMode) {
	case "fixed":
		if p.FixedPassword != "" {
			return p.FixedPassword
		}
		return randomFromCharset("0123456789", p.PasswordLength)
	case "same_as_username":
		return username
	case "random_digits":
		return p.PasswordPrefix + randomFromCharset("0123456789", p.PasswordLength)
	case "random_alpha":
		return p.PasswordPrefix + randomFromCharset("abcdefghjkmnpqrstuvwxyz", p.PasswordLength)
	case "random_alnum":
		return p.PasswordPrefix + randomFromCharset("abcdefghjkmnpqrstuvwxyz23456789", p.PasswordLength)
	case "random_strong":
		return p.PasswordPrefix + randomFromCharset("abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789@#$!", p.PasswordLength)
	case "custom_mask":
		mask := p.PasswordMask
		if mask == "" {
			mask = "######"
		}
		return p.PasswordPrefix + expandPatternMask(mask)
	default:
		return p.PasswordPrefix + randomFromCharset("0123456789", p.PasswordLength)
	}
}

// expandPatternMask replaces:
// '#' -> random digit (0-9)
// 'a' -> random lowercase letter (a-z, unambiguous)
// 'A' -> random uppercase letter (A-Z, unambiguous)
// '*' -> random alphanumeric (a-z0-9, unambiguous)
// Any other character is preserved verbatim.
func expandPatternMask(mask string) string {
	var b strings.Builder
	for _, ch := range mask {
		switch ch {
		case '#':
			b.WriteString(randomFromCharset("0123456789", 1))
		case 'a':
			b.WriteString(randomFromCharset("abcdefghjkmnpqrstuvwxyz", 1))
		case 'A':
			b.WriteString(randomFromCharset("ABCDEFGHJKLMNPQRSTUVWXYZ", 1))
		case '*':
			b.WriteString(randomFromCharset("abcdefghjkmnpqrstuvwxyz23456789", 1))
		default:
			b.WriteRune(ch)
		}
	}
	return b.String()
}

func randomFromCharset(charset string, n int) string {
	if n <= 0 {
		return ""
	}
	var b strings.Builder
	max := big.NewInt(int64(len(charset)))
	for i := 0; i < n; i++ {
		idx, _ := rand.Int(rand.Reader, max)
		b.WriteByte(charset[idx.Int64()])
	}
	return b.String()
}

// handlePreviewAccountPattern generates live sample username/password pairs without touching the DB.
func (s *Server) handlePreviewAccountPattern(w http.ResponseWriter, r *http.Request) {
	var spec AccountPatternSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	spec.normalize()
	n := spec.Count
	if n <= 0 {
		n = 3
	}
	if n > 10 {
		n = 10
	}
	type pair struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	samples := make([]pair, 0, n)
	for i := 0; i < n; i++ {
		u := spec.GenerateUsername(i)
		samples = append(samples, pair{
			Username: u,
			Password: spec.GeneratePassword(u),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"samples": samples})
}

// CreatedAccountItem includes generated credentials + optional 3X-UI links returned immediately after creation.
type CreatedAccountItem struct {
	UserID        string `json:"user_id"`
	Username      string `json:"username"`
	PasswordPlain string `json:"password_plain"`
	XUIShareLink  string `json:"xui_share_link,omitempty"`
	XUISubURL     string `json:"xui_sub_url,omitempty"`
}

// handleBatchCreateUsers creates 1..500 users using full IBSng Account Creator patterns,
// deducts reseller credit if applicable, auto-provisions 3X-UI if bound to group, and saves to Add User Saves.
func (s *Server) handleBatchCreateUsers(w http.ResponseWriter, r *http.Request) {
	var spec AccountPatternSpec
	if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if spec.Count <= 0 || spec.Count > 500 {
		writeErr(w, http.StatusBadRequest, "count must be between 1 and 500")
		return
	}
	spec.normalize()

	var grp *models.UserGroup
	var groupIDPtr *string
	groupName := ""
	if spec.GroupID != "" {
		if g, err := s.Store.GetGroup(r.Context(), spec.GroupID); err == nil {
			grp = g
			groupIDPtr = &g.ID
			groupName = g.Name
		}
	}

	if err := s.checkResellerGroupAndQuota(r.Context(), r, groupIDPtr, spec.Count); err != nil {
		writeErr(w, http.StatusForbidden, err.Error())
		return
	}
	if grp != nil && grp.Price > 0 {
		totalCost := grp.Price * float64(spec.Count)
		if err := s.chargeReseller(r.Context(), r, totalCost, "account_creator", fmt.Sprintf("ساخت %d کاربر با Account Creator در گروه %s", spec.Count, grp.Name)); err != nil {
			writeErr(w, http.StatusPaymentRequired, err.Error())
			return
		}
	}

	claims := getClaims(r)
	save := &models.AddUserSave{
		AdminID:       claims.AdminID,
		AdminUsername: claims.Username,
		GroupID:       groupIDPtr,
		GroupName:     groupName,
		Comment:       spec.Comment,
	}

	created := make([]CreatedAccountItem, 0, spec.Count)
	seqOffset := 0

	for i := 0; i < spec.Count; i++ {
		var uname string
		for attempt := 0; attempt < 20; attempt++ {
			candidate := spec.GenerateUsername(i + seqOffset)
			if _, err := s.Store.GetUserByUsername(r.Context(), candidate); err != nil {
				uname = candidate
				break
			}
			if spec.UsernameMode == "sequential" {
				seqOffset++
			}
		}
		if uname == "" {
			uname = fmt.Sprintf("%s%s%s", spec.UsernamePrefix, randomFromCharset("0123456789", 6), spec.UsernameSuffix)
		}

		pass := spec.GeneratePassword(uname)
		u := &models.User{
			Username:      uname,
			PasswordPlain: pass,
			FullName:      spec.FullName,
			Phone:         spec.Phone,
			GroupID:       groupIDPtr,
			OwnerAdminID:  &claims.AdminID,
			Status:        "active",
			TrafficMode:   "inherit",
			CreditBalance: spec.CreditBalance,
			Comment:       spec.Comment,
		}
		if grp != nil && grp.Price > 0 && spec.CreditBalance == 0 {
			u.CreditBalance = grp.Price
		}
		if err := s.Store.CreateUser(r.Context(), u); err == nil {
			if s.XUI != nil && grp != nil && grp.XUIPanelID != nil && *grp.XUIPanelID != "" && grp.XUIInboundID > 0 {
				_ = s.XUI.ProvisionUser(r.Context(), u, grp, *grp.XUIPanelID, grp.XUIInboundID)
			}
			save.Details = append(save.Details, models.AddUserSaveDetail{
				UserID:        u.ID,
				Username:      u.Username,
				PasswordPlain: u.PasswordPlain,
			})
			created = append(created, CreatedAccountItem{
				UserID:        u.ID,
				Username:      u.Username,
				PasswordPlain: u.PasswordPlain,
				XUIShareLink:  u.XUIShareLink,
				XUISubURL:     u.XUISubURL,
			})
		}
	}

	save.UserCount = len(save.Details)
	if err := s.Store.CreateAddUserSave(r.Context(), save); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "account_creator", "add_user_save", save.ID, map[string]string{
		"count":         strconv.Itoa(save.UserCount),
		"group":         groupName,
		"username_mode": spec.UsernameMode,
		"password_mode": spec.PasswordMode,
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"save":    save,
		"created": created,
	})
}
