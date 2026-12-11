package ras

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
)

// AccessPolicy is the computed effective policy for a user session (after Group + Plan + User overrides).
type AccessPolicy struct {
	DownloadKbps       int
	UploadKbps         int
	BurstDownloadKbps  int
	BurstUploadKbps    int
	BurstThresholdKbps int
	BurstTimeSec       int
	SessionTimeoutSec  int64 // 0 = no timeout
	RemainingBytes     int64 // 0 = unlimited
	InterimIntervalSec int
	StaticIP           string
	FramedPool         string
	ReplyAttributes    []models.ReplyAttribute
}

// RemoteSession represents a live session fetched directly from a RAS (e.g. MikroTik RouterOS API).
type RemoteSession struct {
	Username      string `json:"username"`
	SessionID     string `json:"session_id"`
	Service       string `json:"service"` // l2tp, pptp, sstp, pppoe, ovpn, etc.
	CallerID      string `json:"caller_id"`
	Address       string `json:"address"`
	Uptime        string `json:"uptime"`
	InternalRowID string `json:"internal_row_id"`
}

// TestResult reports connectivity test status for a RAS device.
type TestResult struct {
	OK      bool   `json:"ok"`
	Vendor  string `json:"vendor"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

// Driver defines the Universal RAS contract implemented by every NAS vendor plugin.
type Driver interface {
	Vendor() string
	ApplyReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry)
	DisconnectSession(ctx context.Context, dev *models.RASDevice, sess *models.ActiveSession) error
	ChangeRateLimit(ctx context.Context, dev *models.RASDevice, sess *models.ActiveSession, downKbps, upKbps int) error
	FetchOnlineSessions(ctx context.Context, dev *models.RASDevice) ([]RemoteSession, error)
	TestConnection(ctx context.Context, dev *models.RASDevice) TestResult
}

// Manager holds all registered RAS drivers and dispatches calls by vendor name.
type Manager struct {
	mu      sync.RWMutex
	drivers map[string]Driver
	coa     *radius.CoAClient
	dictReg *dict.Registry
}

func NewManager(coa *radius.CoAClient, reg *dict.Registry) *Manager {
	m := &Manager{
		drivers: make(map[string]Driver),
		coa:     coa,
		dictReg: reg,
	}

	// Register built-in universal drivers
	m.Register(NewMikroTikDriver(coa))
	m.Register(NewGenericDriver("generic", coa))
	m.Register(NewCiscoDriver(coa))
	m.Register(NewHuaweiDriver(coa))
	m.Register(NewJuniperDriver(coa))
	m.Register(NewAccelPPPDriver(coa))
	m.Register(NewWISPrDriver("coovachilli", coa))
	m.Register(NewWISPrDriver("pfsense", coa))
	m.Register(NewWISPrDriver("openvpn", coa))
	m.Register(NewWISPrDriver("ocserv", coa))
	m.Register(NewWISPrDriver("wireguard", coa))

	return m
}

func (m *Manager) Register(d Driver) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.drivers[strings.ToLower(d.Vendor())] = d
}

// Get returns the vendor-specific driver, falling back to the universal "generic" RADIUS driver.
func (m *Manager) Get(vendor string) Driver {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if d, ok := m.drivers[strings.ToLower(strings.TrimSpace(vendor))]; ok {
		return d
	}
	return m.drivers["generic"]
}

func (m *Manager) SupportedVendors() []string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]string, 0, len(m.drivers))
	for k := range m.drivers {
		out = append(out, k)
	}
	return out
}

// applyCommonReplyAttributes attaches standard RFC attributes + custom VSA reply attributes.
func applyCommonReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry) {
	if policy.SessionTimeoutSec > 0 {
		timeout := policy.SessionTimeoutSec
		if timeout > 0xFFFFFFFF {
			timeout = 0xFFFFFFFF
		}
		pkt.AddUint32(dict.AttrSessionTimeout, uint32(timeout))
	}
	if policy.InterimIntervalSec > 0 {
		pkt.AddUint32(dict.AttrAcctInterimInterval, uint32(policy.InterimIntervalSec))
	}
	if policy.StaticIP != "" {
		_ = pkt.AddIPv4(dict.AttrFramedIPAddress, policy.StaticIP)
	} else if policy.FramedPool != "" {
		pkt.AddString(dict.AttrFramedPool, policy.FramedPool)
	}

	// Custom standard or VSA reply attributes defined on Plan/Group/User
	for _, ra := range policy.ReplyAttributes {
		if ra.Name == "" || ra.Value == "" {
			continue
		}
		if stdID, ok := reg.LookupStandard(ra.Name); ok {
			switch stdID {
			case dict.AttrSessionTimeout, dict.AttrIdleTimeout, dict.AttrAcctInterimInterval, dict.AttrServiceType, dict.AttrFramedProtocol:
				if b, err := dict.EncodeValue("integer", ra.Value); err == nil {
					pkt.AddAttr(stdID, b)
				}
			case dict.AttrFramedIPAddress, dict.AttrFramedIPNetmask:
				if b, err := dict.EncodeValue("ipaddr", ra.Value); err == nil {
					pkt.AddAttr(stdID, b)
				}
			default:
				pkt.AddString(stdID, ra.Value)
			}
			continue
		}
		if def, ok := reg.LookupVSA(ra.Name); ok {
			if b, err := dict.EncodeValue(def.DataType, ra.Value); err == nil {
				pkt.AddVSA(def.VendorID, def.AttrID, b)
			}
		}
	}
}

// FormatMikroTikRateLimit builds RouterOS rate-limit string: "rx/tx [burst-rx/burst-tx thresh-rx/thresh-tx time/time]".
// Note: From MikroTik's perspective, rx-rate is upload (client -> router) and tx-rate is download (router -> client).
func FormatMikroTikRateLimit(p AccessPolicy) string {
	if p.DownloadKbps <= 0 && p.UploadKbps <= 0 {
		return ""
	}
	up := p.UploadKbps
	down := p.DownloadKbps
	if up <= 0 {
		up = down
	}
	if down <= 0 {
		down = up
	}
	base := fmt.Sprintf("%dk/%dk", up, down)
	if p.BurstDownloadKbps > 0 && p.BurstUploadKbps > 0 && p.BurstTimeSec > 0 {
		threshUp := p.BurstThresholdKbps
		threshDown := p.BurstThresholdKbps
		if threshUp <= 0 {
			threshUp = up * 3 / 4
			threshDown = down * 3 / 4
		}
		return fmt.Sprintf("%s %dk/%dk %dk/%dk %d/%d",
			base,
			p.BurstUploadKbps, p.BurstDownloadKbps,
			threshUp, threshDown,
			p.BurstTimeSec, p.BurstTimeSec,
		)
	}
	return base
}
