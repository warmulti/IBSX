package ras

import (
	"context"
	"fmt"

	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
)

// MikroTikDriver provides first-class support for MikroTik RouterOS (L2TP, PPTP, SSTP, PPPoE, Hotspot)
// via RADIUS VSAs, RFC 5176 CoA/PoD (port 3799), and RouterOS Binary API (port 8728/8729).
type MikroTikDriver struct {
	coa *radius.CoAClient
}

func NewMikroTikDriver(coa *radius.CoAClient) *MikroTikDriver {
	return &MikroTikDriver{coa: coa}
}

func (d *MikroTikDriver) Vendor() string { return "mikrotik" }

func (d *MikroTikDriver) ApplyReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry) {
	applyCommonReplyAttributes(pkt, policy, reg)

	if rl := FormatMikroTikRateLimit(policy); rl != "" {
		pkt.AddVSAString(dict.VendorMikroTik, 8, rl) // Mikrotik-Rate-Limit
	}

	// Enforce remaining traffic limit directly on RouterOS using 64-bit Total-Limit + Gigawords
	if policy.RemainingBytes > 0 {
		low := uint32(uint64(policy.RemainingBytes) & 0xFFFFFFFF)
		high := uint32(uint64(policy.RemainingBytes) >> 32)
		pkt.AddVSAUint32(dict.VendorMikroTik, 17, low) // Mikrotik-Total-Limit
		if high > 0 {
			pkt.AddVSAUint32(dict.VendorMikroTik, 18, high) // Mikrotik-Total-Limit-Gigawords
		}
	}
}

func (d *MikroTikDriver) DisconnectSession(ctx context.Context, dev *models.RASDevice, sess *models.ActiveSession) error {
	var coaErr error
	// 1. Primary: RFC 5176 PoD (Disconnect-Request on UDP 3799)
	if dev.CoAEnabled && d.coa != nil {
		coaErr = d.coa.SendDisconnect(ctx, radius.DisconnectParams{
			NASIP:           dev.IPAddress,
			CoAPort:         dev.CoAPort,
			Secret:          dev.RadiusSecret,
			Username:        sess.Username,
			AcctSessionID:   sess.AcctSessionID,
			FramedIPAddress: sess.FramedIPAddress,
			NASPortID:       sess.NASPortID,
		})
		if coaErr == nil {
			return nil
		}
	}

	// 2. Fallback: RouterOS API /ppp/active/remove (works even if UDP 3799 is blocked)
	if dev.APIHost != "" || dev.APIUsername != "" {
		host := dev.APIHost
		if host == "" {
			host = dev.IPAddress
		}
		client, err := DialRouterOS(ctx, host, dev.APIPort, dev.APIUseTLS, dev.APIUsername, dev.APIPassword)
		if err != nil {
			if coaErr != nil {
				return fmt.Errorf("CoA failed (%v) and RouterOS API failed (%w)", coaErr, err)
			}
			return err
		}
		defer client.Close()

		rows, err := client.Run("/ppp/active/print", "?name="+sess.Username)
		if err != nil {
			return err
		}
		removed := 0
		for _, row := range rows {
			// Match by session-id or address if provided, otherwise remove matching username row
			if sess.FramedIPAddress != "" && row["address"] != "" && row["address"] != sess.FramedIPAddress {
				continue
			}
			if id := row[".id"]; id != "" {
				if _, err := client.Run("/ppp/active/remove", "=.id="+id); err == nil {
					removed++
				}
			}
		}
		if removed > 0 {
			return nil
		}
		return fmt.Errorf("session not found on MikroTik /ppp/active (CoA err: %v)", coaErr)
	}

	if coaErr != nil {
		return coaErr
	}
	return fmt.Errorf("neither CoA nor RouterOS API is configured for RAS %s", dev.Name)
}

func (d *MikroTikDriver) ChangeRateLimit(ctx context.Context, dev *models.RASDevice, sess *models.ActiveSession, downKbps, upKbps int) error {
	if !dev.CoAEnabled || d.coa == nil {
		return fmt.Errorf("CoA is disabled on RAS %s", dev.Name)
	}
	rl := FormatMikroTikRateLimit(AccessPolicy{DownloadKbps: downKbps, UploadKbps: upKbps})
	if rl == "" {
		return fmt.Errorf("invalid rate limit down=%d up=%d", downKbps, upKbps)
	}
	return d.coa.SendCoA(ctx, radius.CoAParams{
		NASIP:           dev.IPAddress,
		CoAPort:         dev.CoAPort,
		Secret:          dev.RadiusSecret,
		Username:        sess.Username,
		AcctSessionID:   sess.AcctSessionID,
		FramedIPAddress: sess.FramedIPAddress,
		ExtraVSAs: []struct {
			VendorID uint32
			AttrID   uint8
			Value    []byte
		}{
			{VendorID: dict.VendorMikroTik, AttrID: 8, Value: []byte(rl)},
		},
	})
}

func (d *MikroTikDriver) FetchOnlineSessions(ctx context.Context, dev *models.RASDevice) ([]RemoteSession, error) {
	if dev.APIUsername == "" {
		return nil, fmt.Errorf("RouterOS API credentials not configured for %s", dev.Name)
	}
	host := dev.APIHost
	if host == "" {
		host = dev.IPAddress
	}
	client, err := DialRouterOS(ctx, host, dev.APIPort, dev.APIUseTLS, dev.APIUsername, dev.APIPassword)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	rows, err := client.Run("/ppp/active/print")
	if err != nil {
		return nil, err
	}
	out := make([]RemoteSession, 0, len(rows))
	for _, r := range rows {
		out = append(out, RemoteSession{
			Username:      r["name"],
			SessionID:     r["session-id"],
			Service:       r["service"],
			CallerID:      r["caller-id"],
			Address:       r["address"],
			Uptime:        r["uptime"],
			InternalRowID: r[".id"],
		})
	}
	return out, nil
}

func (d *MikroTikDriver) TestConnection(ctx context.Context, dev *models.RASDevice) TestResult {
	if dev.APIUsername == "" {
		return TestResult{
			OK:      true,
			Vendor:  "mikrotik",
			Message: "RADIUS profile ready (configure RouterOS API credentials to test live API sync)",
		}
	}
	host := dev.APIHost
	if host == "" {
		host = dev.IPAddress
	}
	client, err := DialRouterOS(ctx, host, dev.APIPort, dev.APIUseTLS, dev.APIUsername, dev.APIPassword)
	if err != nil {
		return TestResult{
			OK:      false,
			Vendor:  "mikrotik",
			Message: fmt.Sprintf("RouterOS API connection failed: %v", err),
		}
	}
	defer client.Close()

	rows, err := client.Run("/system/identity/print")
	if err != nil {
		return TestResult{OK: false, Vendor: "mikrotik", Message: err.Error()}
	}
	identity := "MikroTik"
	if len(rows) > 0 && rows[0]["name"] != "" {
		identity = rows[0]["name"]
	}
	return TestResult{
		OK:      true,
		Vendor:  "mikrotik",
		Message: fmt.Sprintf("Connected to RouterOS API successfully (Identity: %s)", identity),
		Details: fmt.Sprintf("host=%s port=%d tls=%v", host, dev.APIPort, dev.APIUseTLS),
	}
}
