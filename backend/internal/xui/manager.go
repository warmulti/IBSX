package xui

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/store"
)

// Manager coordinates provisioning, updating, deleting, and background traffic syncing across all 3X-UI panels.
type Manager struct {
	Store store.Repository
}

func NewManager(st store.Repository) *Manager {
	return &Manager{Store: st}
}

// TestPanel logs into a 3X-UI panel and lists its inbounds to verify connectivity & credentials.
func (m *Manager) TestPanel(ctx context.Context, panel *models.XUIPanel) ([]InboundSummary, error) {
	c := NewClient(panel)
	if err := c.Login(ctx); err != nil {
		return nil, err
	}
	return c.ListInbounds(ctx)
}

// ProvisionUser creates or updates an Xray client on the specified Sanaei 3X-UI panel + inbound
// and updates the user's xui_* fields (UUID, subId, shareLink, subURL) in PostgreSQL.
func (m *Manager) ProvisionUser(ctx context.Context, u *models.User, grp *models.UserGroup, panelID string, inboundID int) error {
	panel, err := m.Store.GetXUIPanel(ctx, panelID)
	if err != nil {
		return fmt.Errorf("3x-ui panel not found: %w", err)
	}
	if !panel.IsActive {
		return ErrPanelInactive
	}

	c := NewClient(panel)
	inb, err := c.GetInbound(ctx, inboundID)
	if err != nil {
		return err
	}

	isUpdate := u.XUIClientUUID != "" && u.XUIPanelID != nil && *u.XUIPanelID == panelID && u.XUIInboundID == inboundID
	clientKey := u.XUIClientUUID
	if clientKey == "" {
		clientKey = uuid.NewString()
	}
	subID := u.XUISubID
	if subID == "" {
		subID = randomHex(8)
	}
	email := u.XUIEmail
	if email == "" {
		email = u.Username
	}

	spec := m.buildClientSpec(u, grp, inb, clientKey, subID, email)

	if isUpdate {
		err = c.UpdateClient(ctx, clientKey, inboundID, spec)
	} else {
		err = c.AddClient(ctx, inboundID, spec)
	}
	if err != nil {
		return err
	}

	u.XUIPanelID = &panel.ID
	u.XUIInboundID = inboundID
	u.XUIClientUUID = clientKey
	u.XUISubID = subID
	u.XUIEmail = email
	u.XUIShareLink = BuildShareLink(panel, inb, clientKey, email, spec.Flow)
	u.XUISubURL = BuildSubURL(panel, subID)

	return m.Store.UpdateUser(ctx, u)
}

// SyncUserState pushes updated status (Lock/Unlock), quota, or expiry changes to 3X-UI if the user is bound to one.
func (m *Manager) SyncUserState(ctx context.Context, u *models.User) error {
	if u.XUIPanelID == nil || *u.XUIPanelID == "" || u.XUIInboundID <= 0 || u.XUIClientUUID == "" {
		return nil
	}
	var grp *models.UserGroup
	if u.GroupID != nil && *u.GroupID != "" {
		grp, _ = m.Store.GetGroup(ctx, *u.GroupID)
	}
	return m.ProvisionUser(ctx, u, grp, *u.XUIPanelID, u.XUIInboundID)
}

// ResetUserTraffic resets the user's traffic counter on 3X-UI (called on Monthly reset or Recharge).
func (m *Manager) ResetUserTraffic(ctx context.Context, u *models.User) error {
	if u.XUIPanelID == nil || *u.XUIPanelID == "" || u.XUIInboundID <= 0 || u.XUIEmail == "" {
		return nil
	}
	panel, err := m.Store.GetXUIPanel(ctx, *u.XUIPanelID)
	if err != nil {
		return err
	}
	c := NewClient(panel)
	if err := c.ResetClientTraffic(ctx, u.XUIInboundID, u.XUIEmail); err != nil {
		return err
	}
	u.XUILastSyncedBytes = 0
	return m.Store.UpdateUser(ctx, u)
}

// DeleteUserFromPanel removes the Xray client from 3X-UI when deleting the subscriber.
func (m *Manager) DeleteUserFromPanel(ctx context.Context, u *models.User) error {
	if u.XUIPanelID == nil || *u.XUIPanelID == "" || u.XUIInboundID <= 0 || u.XUIClientUUID == "" {
		return nil
	}
	panel, err := m.Store.GetXUIPanel(ctx, *u.XUIPanelID)
	if err != nil {
		return err
	}
	return NewClient(panel).DeleteClient(ctx, u.XUIInboundID, u.XUIClientUUID)
}

// SyncPanel pulls live traffic usage from a 3X-UI panel into IBS-Next users,
// handles Monthly Traffic auto-resets, and disables expired users on 3X-UI.
func (m *Manager) SyncPanel(ctx context.Context, panel *models.XUIPanel) (int, error) {
	c := NewClient(panel)
	inbounds, err := c.ListInbounds(ctx)
	now := time.Now()
	if err != nil {
		panel.LastStatus = "error: " + err.Error()
		_ = m.Store.UpdateXUIPanelStatus(ctx, panel.ID, now, panel.LastStatus)
		return 0, err
	}

	// Build email -> total bytes (up+down) lookup
	statsByEmail := make(map[string]ClientStat)
	for _, inb := range inbounds {
		for _, cs := range inb.ClientStats {
			statsByEmail[strings.ToLower(cs.Email)] = cs
		}
	}

	users, err := m.Store.ListUsers(ctx, "", "", "")
	if err != nil {
		return 0, err
	}

	synced := 0
	for _, u := range users {
		if u.XUIPanelID == nil || *u.XUIPanelID != panel.ID || u.XUIEmail == "" {
			continue
		}
		cs, ok := statsByEmail[strings.ToLower(u.XUIEmail)]
		if !ok {
			continue
		}

		// 1. Check if monthly billing cycle rolled over -> reset 3X-UI client traffic too!
		if u.MonthlyResetAt != nil && !now.Before(*u.MonthlyResetAt) {
			if refreshed, err := m.Store.ResetUserMonthlyUsageIfDue(ctx, u.ID, now); err == nil {
				u = refreshed
			}
			_ = c.ResetClientTraffic(ctx, u.XUIInboundID, u.XUIEmail)
			u.XUILastSyncedBytes = 0
			_ = m.Store.UpdateUser(ctx, u)
			synced++
			continue
		}

		// 2. Compute positive delta bytes since last sync
		totalRemote := cs.Up + cs.Down
		delta := totalRemote - u.XUILastSyncedBytes
		if delta > 0 {
			if updated, err := m.Store.AddUserUsage(ctx, u.ID, delta, 0, now); err == nil {
				u = updated
			}
			u.XUILastSyncedBytes = totalRemote
			_ = m.Store.UpdateUser(ctx, u)
		} else if totalRemote < u.XUILastSyncedBytes {
			// Counter was manually reset on 3X-UI
			u.XUILastSyncedBytes = totalRemote
			_ = m.Store.UpdateUser(ctx, u)
		}

		// 3. Enforce expiration on 3X-UI
		if u.ExpiresAt != nil && now.After(*u.ExpiresAt) && u.Status == "active" {
			u.Status = "expired"
			_ = m.Store.UpdateUser(ctx, u)
			_ = m.SyncUserState(ctx, u)
		}
		synced++
	}

	panel.LastStatus = fmt.Sprintf("ok (%d inbounds, %d users synced)", len(inbounds), synced)
	_ = m.Store.UpdateXUIPanelStatus(ctx, panel.ID, now, panel.LastStatus)
	return synced, nil
}

// StartSyncLoop runs periodic background traffic synchronization across all active 3X-UI panels.
func (m *Manager) StartSyncLoop(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 60 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				panels, err := m.Store.ListXUIPanels(ctx)
				if err != nil {
					continue
				}
				for _, p := range panels {
					if !p.IsActive {
						continue
					}
					syncCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
					if n, err := m.SyncPanel(syncCtx, p); err != nil {
						log.Printf("[3X-UI] sync failed panel=%s: %v", p.Name, err)
					} else if n > 0 {
						log.Printf("[3X-UI] synced panel=%s users=%d", p.Name, n)
					}
					cancel()
				}
			}
		}
	}()
	log.Printf("[3X-UI] Background sync worker started (interval=%s)", interval)
}

func (m *Manager) buildClientSpec(u *models.User, grp *models.UserGroup, inb *InboundSummary, clientKey, subID, email string) ClientSpec {
	// Resolve Traffic Limit (Monthly / Total / Unlimited)
	mode := u.TrafficMode
	if (mode == "" || mode == "inherit") && grp != nil {
		mode = grp.TrafficMode
	}
	var totalBytes int64
	switch mode {
	case "unlimited":
		totalBytes = 0
	case "monthly":
		totalBytes = u.MonthlyTrafficLimitBytes
		if totalBytes <= 0 && grp != nil {
			totalBytes = grp.MonthlyTrafficBytes
		}
	case "total":
		totalBytes = u.TrafficLimitBytes
		if totalBytes <= 0 && grp != nil {
			totalBytes = grp.TotalTrafficBytes
		}
	case "monthly_and_total":
		mLim := u.MonthlyTrafficLimitBytes
		if mLim <= 0 && grp != nil {
			mLim = grp.MonthlyTrafficBytes
		}
		tLim := u.TrafficLimitBytes
		if tLim <= 0 && grp != nil {
			tLim = grp.TotalTrafficBytes
		}
		if mLim > 0 && (tLim <= 0 || mLim < tLim) {
			totalBytes = mLim
		} else {
			totalBytes = tLim
		}
	}

	// Resolve Expiry Time (ms) — 3X-UI supports negative ms for "start on first connect"!
	var expiryMs int64
	if u.ExpiresAt != nil {
		expiryMs = u.ExpiresAt.UnixMilli()
	} else if u.RelExpValue != nil && *u.RelExpValue > 0 {
		if target := models.AddDuration(time.Now(), *u.RelExpValue, u.RelExpUnit); target != nil {
			expiryMs = -time.Until(*target).Milliseconds()
		}
	} else if grp != nil && grp.DurationValue > 0 && grp.DurationUnit != "unlimited" {
		if target := models.AddDuration(time.Now(), grp.DurationValue, grp.DurationUnit); target != nil {
			if grp.ExpireMode == "first_login" {
				expiryMs = -time.Until(*target).Milliseconds()
			} else {
				expiryMs = target.UnixMilli()
			}
		}
	}

	limitIP := 0
	if u.SimultaneousUse != nil && *u.SimultaneousUse > 0 {
		limitIP = *u.SimultaneousUse
	} else if grp != nil && grp.SimultaneousUse != nil && *grp.SimultaneousUse > 0 {
		limitIP = *grp.SimultaneousUse
	}

	spec := ClientSpec{
		Email:      email,
		LimitIP:    limitIP,
		TotalGB:    totalBytes,
		ExpiryTime: expiryMs,
		Enable:     u.Status == "active",
		SubID:      subID,
	}
	if strings.EqualFold(inb.Protocol, "trojan") {
		spec.Password = clientKey
	} else {
		spec.ID = clientKey
		spec.Flow = DetectDefaultFlow(inb)
	}
	return spec
}

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
