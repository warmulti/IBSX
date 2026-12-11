package billing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
)

// EventHook receives real-time AAA notifications (e.g. for WebSocket broadcast to Admin UI).
type EventHook func(eventType string, payload any)

// Engine implements the complete IBSng-equivalent AAA, Charge Rule, FUP, and Accounting engine.
type Engine struct {
	Store   store.Repository
	RAS     *ras.Manager
	Dict    *dict.Registry
	OnEvent EventHook
}

func NewEngine(st store.Repository, rasMgr *ras.Manager, reg *dict.Registry) *Engine {
	return &Engine{
		Store: st,
		RAS:   rasMgr,
		Dict:  reg,
	}
}

// ResolveRAS implements radius.SecretResolver.
func (e *Engine) ResolveRAS(ctx context.Context, srcIP string, nasID string) (*models.RASDevice, error) {
	dev, err := e.Store.FindRASByIPOrNASID(ctx, srcIP, nasID)
	if err != nil {
		return nil, err
	}
	_ = e.Store.TouchRASLastSeen(ctx, dev.ID)
	return dev, nil
}

// HandleAuth implements radius.Handler for Access-Request (PAP, CHAP, MS-CHAPv2 + MPPE).
func (e *Engine) HandleAuth(ctx context.Context, dev *models.RASDevice, req *radius.Packet) *radius.Packet {
	username := strings.TrimSpace(req.GetString(dict.AttrUserName))
	callingStation := req.GetString(dict.AttrCallingStationID)
	nasIP := req.GetIPv4(dict.AttrNASIPAddress)
	if nasIP == "" {
		nasIP = dev.IPAddress
	}

	authMethod := detectAuthMethod(req)

	reject := func(reason string) *radius.Packet {
		log.Printf("[AAA] REJECT user=%q ras=%s method=%s reason=%q", username, dev.Name, authMethod, reason)
		entry := &models.AuthLog{
			Username:         username,
			RASID:            dev.ID,
			RASName:          dev.Name,
			NASIPAddress:     nasIP,
			CallingStationID: callingStation,
			AuthMethod:       authMethod,
			Result:           "REJECT",
			RejectReason:     reason,
			CreatedAt:        time.Now(),
		}
		_ = e.Store.AppendAuthLog(ctx, entry)
		e.emit("auth_reject", entry)

		resp := req.Response(radius.CodeAccessReject)
		resp.AddString(dict.AttrReplyMessage, reason)
		return resp
	}

	if username == "" {
		return reject("Missing User-Name")
	}

	user, err := e.Store.GetUserByUsername(ctx, username)
	if err != nil {
		return reject("User not found")
	}

	// 1. Account Status
	if user.Status != "active" {
		return reject(fmt.Sprintf("Account status is %s", user.Status))
	}

	// 2. Password Authentication (PAP / CHAP / MS-CHAPv2)
	var mschapRes *radius.MSCHAPv2Result
	switch authMethod {
	case "MS-CHAPv2":
		ch, _ := req.GetVSA(dict.VendorMicrosoft, 11)
		resp2, _ := req.GetVSA(dict.VendorMicrosoft, 25)
		mschapRes, err = radius.VerifyMSCHAPv2(username, user.PasswordPlain, ch, resp2, req.Authenticator, req.Secret)
		if err != nil {
			return reject("Invalid password (MS-CHAPv2)")
		}
	case "CHAP":
		chapPass, _ := req.GetAttr(dict.AttrCHAPPassword)
		challenge, ok := req.GetAttr(dict.AttrCHAPChallenge)
		if !ok {
			challenge = req.Authenticator[:]
		}
		if !radius.VerifyCHAP(chapPass, challenge, user.PasswordPlain) {
			return reject("Invalid password (CHAP)")
		}
	case "PAP":
		plain, err := req.DecryptPAPPassword()
		if err != nil || plain != user.PasswordPlain {
			return reject("Invalid password (PAP)")
		}
	default:
		return reject("Unsupported authentication method")
	}

	// 3. Load Group & Charge Plan for IBSng-style attribute inheritance
	var grp *models.UserGroup
	if user.GroupID != nil && *user.GroupID != "" {
		grp, _ = e.Store.GetGroup(ctx, *user.GroupID)
	}
	var plan *models.ChargePlan
	planID := ""
	if user.ChargePlanID != nil && *user.ChargePlanID != "" {
		planID = *user.ChargePlanID
	} else if grp != nil && grp.ChargePlanID != nil && *grp.ChargePlanID != "" {
		planID = *grp.ChargePlanID
	}
	if planID != "" {
		plan, _ = e.Store.GetPlan(ctx, planID)
	}

	// 4. Allowed RAS Restriction
	allowedRAS := user.AllowedRASIDs
	if len(allowedRAS) == 0 && grp != nil {
		allowedRAS = grp.AllowedRASIDs
	}
	if len(allowedRAS) > 0 && !containsStr(allowedRAS, dev.ID) {
		return reject("Access denied from this RAS")
	}

	// 5. MAC / Caller-ID Binding
	if user.MACBinding != "" && callingStation != "" && !strings.EqualFold(user.MACBinding, callingStation) {
		return reject("MAC/Caller-ID mismatch")
	}

	// 6. Allowed Hours Rule
	now := time.Now()
	if plan != nil && plan.Rules.AllowedStartHour != nil && plan.Rules.AllowedEndHour != nil {
		if !hourInWindow(now.Hour(), *plan.Rules.AllowedStartHour, *plan.Rules.AllowedEndHour) {
			return reject("Login outside allowed time window")
		}
	}

	// 7. Expiration & First-Login Activation
	if user.ExpiresAt != nil && now.After(*user.ExpiresAt) {
		user.Status = "expired"
		_ = e.Store.UpdateUser(ctx, user)
		return reject("Account expired")
	}
	if user.FirstLoginAt == nil {
		user.FirstLoginAt = &now
		if user.ExpiresAt == nil && plan != nil && plan.ExpireMode == "first_login" && plan.ValidityDays > 0 {
			exp := now.Add(time.Duration(plan.ValidityDays) * 24 * time.Hour)
			user.ExpiresAt = &exp
		}
		_ = e.Store.UpdateUser(ctx, user)
	}

	// 8. Effective Quotas (Traffic & Time)
	trafficLimit := user.TrafficLimitBytes
	if trafficLimit <= 0 && plan != nil {
		trafficLimit = plan.TrafficLimitBytes
	}
	var remainingBytes int64
	if trafficLimit > 0 {
		remainingBytes = trafficLimit - user.TrafficUsedBytes
		if remainingBytes <= 0 {
			return reject("Traffic quota exhausted")
		}
	}

	timeLimit := user.TimeLimitSeconds
	if timeLimit <= 0 && plan != nil {
		timeLimit = plan.TimeLimitSeconds
	}
	var remainingTimeSec int64
	if timeLimit > 0 {
		remainingTimeSec = timeLimit - user.TimeUsedSeconds
		if remainingTimeSec <= 0 {
			return reject("Time quota exhausted")
		}
	}
	if user.ExpiresAt != nil {
		untilExp := int64(time.Until(*user.ExpiresAt).Seconds())
		if untilExp <= 0 {
			return reject("Account expired")
		}
		if remainingTimeSec <= 0 || untilExp < remainingTimeSec {
			remainingTimeSec = untilExp
		}
	}

	// 9. Simultaneous-Use (Multi-Login Control)
	simUse := 1
	if plan != nil && plan.SimultaneousUse > 0 {
		simUse = plan.SimultaneousUse
	}
	if grp != nil && grp.SimultaneousUse != nil && *grp.SimultaneousUse > 0 {
		simUse = *grp.SimultaneousUse
	}
	if user.SimultaneousUse != nil && *user.SimultaneousUse > 0 {
		simUse = *user.SimultaneousUse
	}
	activeSessions, _ := e.Store.ListUserActiveSessions(ctx, user.Username)
	if len(activeSessions) >= simUse {
		return reject(fmt.Sprintf("Maximum simultaneous sessions reached (%d)", simUse))
	}

	// 10. Compute Effective AccessPolicy (Bandwidth, Burst, FUP, IP Pool, Reply AVPs)
	policy := e.buildEffectivePolicy(ctx, user, grp, plan, remainingBytes, remainingTimeSec)

	// 11. Build Access-Accept via Universal RAS Driver
	resp := req.Response(radius.CodeAccessAccept)
	if mschapRes != nil {
		radius.AttachMSCHAPv2Reply(resp, mschapRes)
	}
	driver := e.RAS.Get(dev.Vendor)
	driver.ApplyReplyAttributes(resp, policy, e.Dict)

	entry := &models.AuthLog{
		Username:         username,
		RASID:            dev.ID,
		RASName:          dev.Name,
		NASIPAddress:     nasIP,
		CallingStationID: callingStation,
		AuthMethod:       authMethod,
		Result:           "ACCEPT",
		CreatedAt:        now,
	}
	_ = e.Store.AppendAuthLog(ctx, entry)
	e.emit("auth_accept", entry)
	log.Printf("[AAA] ACCEPT user=%q ras=%s(%s) method=%s rate=%dk/%dk remBytes=%d remSec=%d",
		username, dev.Name, dev.Vendor, authMethod, policy.UploadKbps, policy.DownloadKbps, policy.RemainingBytes, policy.SessionTimeoutSec)

	return resp
}

// HandleAcct implements radius.Handler for Accounting-Request (Start, Interim-Update, Stop, On/Off).
func (e *Engine) HandleAcct(ctx context.Context, dev *models.RASDevice, req *radius.Packet) *radius.Packet {
	statusType := req.GetUint32(dict.AttrAcctStatusType)
	username := strings.TrimSpace(req.GetString(dict.AttrUserName))
	acctSessID := req.GetString(dict.AttrAcctSessionID)
	nasIP := req.GetIPv4(dict.AttrNASIPAddress)
	if nasIP == "" {
		nasIP = dev.IPAddress
	}
	framedIP := req.GetIPv4(dict.AttrFramedIPAddress)
	callingStation := req.GetString(dict.AttrCallingStationID)
	calledStation := req.GetString(dict.AttrCalledStationID)
	nasPortID := req.GetString(dict.AttrNASPortID)
	sessionTime := int64(req.GetUint32(dict.AttrAcctSessionTime))
	inOctets := req.Get64BitOctets(dict.AttrAcctInputOctets, dict.AttrAcctInputGigawords)
	outOctets := req.Get64BitOctets(dict.AttrAcctOutputOctets, dict.AttrAcctOutputGigawords)
	termCause := dict.TerminateCauseName(req.GetUint32(dict.AttrAcctTerminateCause))
	proto := detectProtocol(req)

	uniqueID := makeAcctUniqueID(dev.ID, acctSessID, username, nasPortID)
	now := time.Now()

	switch statusType {
	case dict.AcctStatusAccountingOn, dict.AcctStatusAccountingOff:
		// RAS rebooted: cleanly close all open sessions for this RAS
		closed, _ := e.Store.DeleteActiveSessionsByRAS(ctx, dev.ID)
		for _, s := range closed {
			_ = e.Store.AppendConnectionLog(ctx, sessionToCDR(s, "NAS-Reboot"))
		}
		log.Printf("[ACCT] Accounting-On/Off from RAS %s: closed %d orphan sessions", dev.Name, len(closed))

	case dict.AcctStatusStart:
		user, _ := e.Store.GetUserByUsername(ctx, username)
		uid := ""
		if user != nil {
			uid = user.ID
		}
		sess := &models.ActiveSession{
			AcctSessionID:    acctSessID,
			AcctUniqueID:     uniqueID,
			UserID:           uid,
			Username:         username,
			RASID:            dev.ID,
			RASName:          dev.Name,
			NASIPAddress:     nasIP,
			NASPortID:        nasPortID,
			FramedIPAddress:  framedIP,
			CallingStationID: callingStation,
			CalledStationID:  calledStation,
			Protocol:         proto,
			StartedAt:        now,
			LastUpdateAt:     now,
		}
		_ = e.Store.UpsertActiveSession(ctx, sess)
		e.emit("session_start", sess)
		log.Printf("[ACCT] START user=%q ras=%s ip=%s sess=%s", username, dev.Name, framedIP, acctSessID)

	case dict.AcctStatusInterimUpdate:
		e.processUsageUpdate(ctx, dev, uniqueID, acctSessID, username, nasIP, nasPortID, framedIP, callingStation, calledStation, proto, sessionTime, inOctets, outOctets, false, "")

	case dict.AcctStatusStop:
		e.processUsageUpdate(ctx, dev, uniqueID, acctSessID, username, nasIP, nasPortID, framedIP, callingStation, calledStation, proto, sessionTime, inOctets, outOctets, true, termCause)
	}

	return req.Response(radius.CodeAccountingResponse)
}

func (e *Engine) processUsageUpdate(
	ctx context.Context,
	dev *models.RASDevice,
	uniqueID, acctSessID, username, nasIP, nasPortID, framedIP, callingStation, calledStation, proto string,
	sessionTime, inOctets, outOctets int64,
	isStop bool,
	termCause string,
) {
	now := time.Now()
	sess, err := e.Store.GetActiveSession(ctx, uniqueID)
	var prevIn, prevOut, prevTime int64
	if err != nil {
		user, _ := e.Store.GetUserByUsername(ctx, username)
		uid := ""
		if user != nil {
			uid = user.ID
		}
		sess = &models.ActiveSession{
			AcctSessionID:    acctSessID,
			AcctUniqueID:     uniqueID,
			UserID:           uid,
			Username:         username,
			RASID:            dev.ID,
			RASName:          dev.Name,
			NASIPAddress:     nasIP,
			NASPortID:        nasPortID,
			FramedIPAddress:  framedIP,
			CallingStationID: callingStation,
			CalledStationID:  calledStation,
			Protocol:         proto,
			StartedAt:        now.Add(-time.Duration(sessionTime) * time.Second),
		}
	} else {
		prevIn = sess.InputOctets
		prevOut = sess.OutputOctets
		prevTime = sess.SessionTimeSec
	}

	deltaIn := max64(0, inOctets-prevIn)
	deltaOut := max64(0, outOctets-prevOut)
	deltaTime := max64(0, sessionTime-prevTime)

	sess.InputOctets = inOctets
	sess.OutputOctets = outOctets
	sess.SessionTimeSec = sessionTime
	if framedIP != "" {
		sess.FramedIPAddress = framedIP
	}
	sess.LastUpdateAt = now

	// Apply IBSng Charge Rules (Download/Upload multipliers + Night-Free window)
	var user *models.User
	var plan *models.ChargePlan
	if sess.UserID != "" {
		user, _ = e.Store.GetUser(ctx, sess.UserID)
	} else {
		user, _ = e.Store.GetUserByUsername(ctx, username)
		if user != nil {
			sess.UserID = user.ID
		}
	}
	if user != nil {
		plan = e.resolveUserPlan(ctx, user)
		billedBytes := computeBilledBytes(deltaIn, deltaOut, plan, now)
		updatedUser, uErr := e.Store.AddUserUsage(ctx, user.ID, billedBytes, deltaTime)
		if uErr == nil {
			user = updatedUser
		}
	}

	if isStop {
		_ = e.Store.DeleteActiveSession(ctx, uniqueID)
		cdr := sessionToCDR(sess, termCause)
		_ = e.Store.AppendConnectionLog(ctx, cdr)
		e.emit("session_stop", cdr)
		log.Printf("[ACCT] STOP user=%q ras=%s dur=%ds in=%d out=%d cause=%s", username, dev.Name, sessionTime, inOctets, outOctets, termCause)
		return
	}

	// Check live FUP & Quota Exhaustion on Interim-Update
	if user != nil {
		if plan != nil && plan.Rules.FUPEnabled && plan.Rules.FUPThresholdBytes > 0 && !sess.FUPApplied &&
			user.TrafficUsedBytes >= plan.Rules.FUPThresholdBytes && plan.Rules.FUPDownloadKbps > 0 {
			sess.FUPApplied = true
			sess.CurrentRateLimit = fmt.Sprintf("%dk/%dk (FUP)", plan.Rules.FUPUploadKbps, plan.Rules.FUPDownloadKbps)
			go func(d *models.RASDevice, s *models.ActiveSession, down, up int) {
				c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				if err := e.RAS.Get(d.Vendor).ChangeRateLimit(c, d, s, down, up); err != nil {
					log.Printf("[FUP] CoA speed change failed for user=%s: %v", s.Username, err)
				} else {
					log.Printf("[FUP] CoA speed drop applied for user=%s -> %dk/%dk", s.Username, up, down)
				}
			}(dev, sess, plan.Rules.FUPDownloadKbps, plan.Rules.FUPUploadKbps)
		}

		if shouldKick, reason := e.ShouldKickUser(user, plan, now); shouldKick {
			log.Printf("[ACCT] Auto-kicking user=%q reason=%q", user.Username, reason)
			go e.KickSession(context.Background(), sess, reason)
		}
	}

	_ = e.Store.UpsertActiveSession(ctx, sess)
	e.emit("session_update", sess)
}

// KickSession disconnects a live session via the appropriate Universal RAS driver (PoD or RouterOS API).
func (e *Engine) KickSession(ctx context.Context, sess *models.ActiveSession, reason string) error {
	dev, err := e.Store.GetRAS(ctx, sess.RASID)
	if err != nil {
		// Still remove local session if RAS record was deleted
		_ = e.Store.DeleteActiveSession(ctx, sess.AcctUniqueID)
		return err
	}
	driver := e.RAS.Get(dev.Vendor)
	err = driver.DisconnectSession(ctx, dev, sess)
	if err != nil {
		log.Printf("[KICK] disconnect error user=%q ras=%s: %v", sess.Username, dev.Name, err)
		return err
	}
	// Cleanly close locally as well in case NAS doesn't echo Acct-Stop immediately
	_ = e.Store.DeleteActiveSession(ctx, sess.AcctUniqueID)
	cdr := sessionToCDR(sess, "Admin-Reset: "+reason)
	_ = e.Store.AppendConnectionLog(ctx, cdr)
	e.emit("session_kicked", cdr)
	return nil
}

// ShouldKickUser evaluates whether a currently online user has breached any IBSng limit.
func (e *Engine) ShouldKickUser(u *models.User, plan *models.ChargePlan, now time.Time) (bool, string) {
	if u.Status != "active" {
		return true, "account_" + u.Status
	}
	if u.ExpiresAt != nil && now.After(*u.ExpiresAt) {
		return true, "expired"
	}
	trafficLimit := u.TrafficLimitBytes
	if trafficLimit <= 0 && plan != nil {
		trafficLimit = plan.TrafficLimitBytes
	}
	if trafficLimit > 0 && u.TrafficUsedBytes >= trafficLimit {
		return true, "traffic_exhausted"
	}
	timeLimit := u.TimeLimitSeconds
	if timeLimit <= 0 && plan != nil {
		timeLimit = plan.TimeLimitSeconds
	}
	if timeLimit > 0 && u.TimeUsedSeconds >= timeLimit {
		return true, "time_exhausted"
	}
	return false, ""
}

func (e *Engine) resolveUserPlan(ctx context.Context, u *models.User) *models.ChargePlan {
	if u.ChargePlanID != nil && *u.ChargePlanID != "" {
		if p, err := e.Store.GetPlan(ctx, *u.ChargePlanID); err == nil {
			return p
		}
	}
	if u.GroupID != nil && *u.GroupID != "" {
		if g, err := e.Store.GetGroup(ctx, *u.GroupID); err == nil && g.ChargePlanID != nil && *g.ChargePlanID != "" {
			if p, err := e.Store.GetPlan(ctx, *g.ChargePlanID); err == nil {
				return p
			}
		}
	}
	return nil
}

func (e *Engine) buildEffectivePolicy(ctx context.Context, u *models.User, g *models.UserGroup, p *models.ChargePlan, remBytes, remSec int64) ras.AccessPolicy {
	pol := ras.AccessPolicy{
		RemainingBytes:     remBytes,
		SessionTimeoutSec:  remSec,
		InterimIntervalSec: 60,
		StaticIP:           u.StaticIP,
	}

	if p != nil {
		pol.DownloadKbps = p.DownloadKbps
		pol.UploadKbps = p.UploadKbps
		pol.BurstDownloadKbps = p.BurstDownloadKbps
		pol.BurstUploadKbps = p.BurstUploadKbps
		pol.BurstThresholdKbps = p.BurstThresholdKbps
		pol.BurstTimeSec = p.BurstTimeSec
		if p.InterimIntervalSec > 0 {
			pol.InterimIntervalSec = p.InterimIntervalSec
		}
		pol.ReplyAttributes = append(pol.ReplyAttributes, p.ReplyAttributes...)

		// Apply FUP speeds immediately on login if already past threshold
		if p.Rules.FUPEnabled && p.Rules.FUPThresholdBytes > 0 && u.TrafficUsedBytes >= p.Rules.FUPThresholdBytes {
			if p.Rules.FUPDownloadKbps > 0 {
				pol.DownloadKbps = p.Rules.FUPDownloadKbps
			}
			if p.Rules.FUPUploadKbps > 0 {
				pol.UploadKbps = p.Rules.FUPUploadKbps
			}
		}
	}

	// Per-user bandwidth overrides
	if u.DownloadKbps != nil && *u.DownloadKbps > 0 {
		pol.DownloadKbps = *u.DownloadKbps
	}
	if u.UploadKbps != nil && *u.UploadKbps > 0 {
		pol.UploadKbps = *u.UploadKbps
	}

	// IP Pool resolution (User override -> Group pool)
	poolID := ""
	if u.IPPoolID != nil && *u.IPPoolID != "" {
		poolID = *u.IPPoolID
	} else if g != nil && g.IPPoolID != nil && *g.IPPoolID != "" {
		poolID = *g.IPPoolID
	}
	if poolID != "" && pol.StaticIP == "" {
		if pool, err := e.Store.GetIPPool(ctx, poolID); err == nil {
			if pool.RASPoolName != "" {
				pol.FramedPool = pool.RASPoolName
			} else {
				pol.FramedPool = pool.Name
			}
		}
	}

	return pol
}

func computeBilledBytes(deltaIn, deltaOut int64, plan *models.ChargePlan, now time.Time) int64 {
	if plan == nil {
		return deltaIn + deltaOut
	}
	downMult := plan.Rules.DownloadMultiplier
	upMult := plan.Rules.UploadMultiplier
	if downMult <= 0 {
		downMult = 1.0
	}
	if upMult <= 0 {
		upMult = 1.0
	}

	total := float64(deltaOut)*downMult + float64(deltaIn)*upMult
	if plan.Rules.NightFreeEnabled && hourInWindow(now.Hour(), plan.Rules.NightStartHour, plan.Rules.NightEndHour) {
		total = total * plan.Rules.NightMultiplier
	}
	if total < 0 {
		return 0
	}
	return int64(total)
}

func hourInWindow(hour, start, end int) bool {
	if start == end {
		return true
	}
	if start < end {
		return hour >= start && hour < end
	}
	// Overnight window (e.g. 23 -> 07)
	return hour >= start || hour < end
}

func detectAuthMethod(req *radius.Packet) string {
	if _, ok := req.GetVSA(dict.VendorMicrosoft, 25); ok {
		return "MS-CHAPv2"
	}
	if _, ok := req.GetAttr(dict.AttrCHAPPassword); ok {
		return "CHAP"
	}
	if _, ok := req.GetAttr(dict.AttrUserPassword); ok {
		return "PAP"
	}
	return "UNKNOWN"
}

func detectProtocol(req *radius.Packet) string {
	portID := strings.ToLower(req.GetString(dict.AttrNASPortID))
	switch {
	case strings.Contains(portID, "l2tp"):
		return "l2tp"
	case strings.Contains(portID, "pptp"):
		return "pptp"
	case strings.Contains(portID, "sstp"):
		return "sstp"
	case strings.Contains(portID, "ovpn") || strings.Contains(portID, "openvpn"):
		return "openvpn"
	case strings.Contains(portID, "wg") || strings.Contains(portID, "wireguard"):
		return "wireguard"
	case strings.Contains(portID, "pppoe"):
		return "pppoe"
	}
	switch req.GetUint32(dict.AttrNASPortType) {
	case 5:
		return "vpn"
	case 15:
		return "pppoe"
	case 19:
		return "wireless"
	default:
		return "ppp"
	}
}

func makeAcctUniqueID(rasID, acctSessID, username, nasPortID string) string {
	h := sha256.Sum256([]byte(rasID + "|" + acctSessID + "|" + username + "|" + nasPortID))
	return hex.EncodeToString(h[:12])
}

func sessionToCDR(s *models.ActiveSession, cause string) *models.ConnectionLog {
	return &models.ConnectionLog{
		AcctSessionID:    s.AcctSessionID,
		AcctUniqueID:     s.AcctUniqueID,
		UserID:           s.UserID,
		Username:         s.Username,
		RASID:            s.RASID,
		RASName:          s.RASName,
		NASIPAddress:     s.NASIPAddress,
		FramedIPAddress:  s.FramedIPAddress,
		CallingStationID: s.CallingStationID,
		Protocol:         s.Protocol,
		StartedAt:        s.StartedAt,
		StoppedAt:        time.Now(),
		SessionTimeSec:   s.SessionTimeSec,
		InputOctets:      s.InputOctets,
		OutputOctets:     s.OutputOctets,
		TerminateCause:   cause,
	}
}

func (e *Engine) emit(eventType string, payload any) {
	if e.OnEvent != nil {
		e.OnEvent(eventType, payload)
	}
}

func containsStr(slice []string, item string) bool {
	for _, s := range slice {
		if strings.EqualFold(s, item) {
			return true
		}
	}
	return false
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
