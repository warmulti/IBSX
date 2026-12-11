package ras

import (
	"context"
	"encoding/binary"
	"fmt"

	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
)

// GenericDriver supports ANY RFC 2865/2866/5176 compliant RAS via standard attributes + custom VSAs.
type GenericDriver struct {
	vendor string
	coa    *radius.CoAClient
}

func NewGenericDriver(vendor string, coa *radius.CoAClient) *GenericDriver {
	return &GenericDriver{vendor: vendor, coa: coa}
}

func (d *GenericDriver) Vendor() string { return d.vendor }

func (d *GenericDriver) ApplyReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry) {
	applyCommonReplyAttributes(pkt, policy, reg)
	// Attach universal WISPr bandwidth attributes as standard fallback if speed is set
	if policy.UploadKbps > 0 {
		pkt.AddVSAUint32(dict.VendorWISPr, 7, uint32(policy.UploadKbps*1000))
	}
	if policy.DownloadKbps > 0 {
		pkt.AddVSAUint32(dict.VendorWISPr, 8, uint32(policy.DownloadKbps*1000))
	}
}

func (d *GenericDriver) DisconnectSession(ctx context.Context, dev *models.RASDevice, sess *models.ActiveSession) error {
	if !dev.CoAEnabled || d.coa == nil {
		return fmt.Errorf("CoA/PoD disabled for RAS %s", dev.Name)
	}
	return d.coa.SendDisconnect(ctx, radius.DisconnectParams{
		NASIP:           dev.IPAddress,
		CoAPort:         dev.CoAPort,
		Secret:          dev.RadiusSecret,
		Username:        sess.Username,
		AcctSessionID:   sess.AcctSessionID,
		FramedIPAddress: sess.FramedIPAddress,
		NASPortID:       sess.NASPortID,
	})
}

func (d *GenericDriver) ChangeRateLimit(ctx context.Context, dev *models.RASDevice, sess *models.ActiveSession, downKbps, upKbps int) error {
	if !dev.CoAEnabled || d.coa == nil {
		return fmt.Errorf("CoA disabled for RAS %s", dev.Name)
	}
	upBuf := make([]byte, 4)
	downBuf := make([]byte, 4)
	binary.BigEndian.PutUint32(upBuf, uint32(upKbps*1000))
	binary.BigEndian.PutUint32(downBuf, uint32(downKbps*1000))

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
			{VendorID: dict.VendorWISPr, AttrID: 7, Value: upBuf},
			{VendorID: dict.VendorWISPr, AttrID: 8, Value: downBuf},
		},
	})
}

func (d *GenericDriver) FetchOnlineSessions(_ context.Context, dev *models.RASDevice) ([]RemoteSession, error) {
	return nil, fmt.Errorf("direct online session pull is not enabled for vendor %s (tracked via RADIUS Accounting)", dev.Vendor)
}

func (d *GenericDriver) TestConnection(_ context.Context, dev *models.RASDevice) TestResult {
	return TestResult{
		OK:      true,
		Vendor:  d.vendor,
		Message: fmt.Sprintf("RADIUS profile active for %s (%s). Waiting for Auth/Acct packets.", dev.Name, dev.IPAddress),
	}
}

// CiscoDriver formats Cisco-AVPair rate-limit attributes (IOS / ASR / BNG).
type CiscoDriver struct{ *GenericDriver }

func NewCiscoDriver(coa *radius.CoAClient) *CiscoDriver {
	return &CiscoDriver{GenericDriver: NewGenericDriver("cisco", coa)}
}

func (d *CiscoDriver) ApplyReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry) {
	applyCommonReplyAttributes(pkt, policy, reg)
	if policy.UploadKbps > 0 {
		bps := policy.UploadKbps * 1000
		burst := bps / 8
		pkt.AddVSAString(dict.VendorCisco, 1, fmt.Sprintf("lcp:interface-config=rate-limit input %d %d %d conform-action transmit exceed-action drop", bps, burst, burst*2))
	}
	if policy.DownloadKbps > 0 {
		bps := policy.DownloadKbps * 1000
		burst := bps / 8
		pkt.AddVSAString(dict.VendorCisco, 1, fmt.Sprintf("lcp:interface-config=rate-limit output %d %d %d conform-action transmit exceed-action drop", bps, burst, burst*2))
	}
}

// HuaweiDriver formats Huawei BNG VSA bandwidth attributes (Vendor 2011).
type HuaweiDriver struct{ *GenericDriver }

func NewHuaweiDriver(coa *radius.CoAClient) *HuaweiDriver {
	return &HuaweiDriver{GenericDriver: NewGenericDriver("huawei", coa)}
}

func (d *HuaweiDriver) ApplyReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry) {
	applyCommonReplyAttributes(pkt, policy, reg)
	if policy.UploadKbps > 0 {
		pkt.AddVSAUint32(dict.VendorHuawei, 2, uint32(policy.UploadKbps*1000)) // Input-Average-Rate
		pkt.AddVSAUint32(dict.VendorHuawei, 3, uint32(policy.UploadKbps*1000)) // Input-Peak-Rate
	}
	if policy.DownloadKbps > 0 {
		pkt.AddVSAUint32(dict.VendorHuawei, 5, uint32(policy.DownloadKbps*1000)) // Output-Average-Rate
		pkt.AddVSAUint32(dict.VendorHuawei, 6, uint32(policy.DownloadKbps*1000)) // Output-Peak-Rate
	}
}

// JuniperDriver formats Juniper/ERX policy attributes (Vendor 2636 / 4874).
type JuniperDriver struct{ *GenericDriver }

func NewJuniperDriver(coa *radius.CoAClient) *JuniperDriver {
	return &JuniperDriver{GenericDriver: NewGenericDriver("juniper", coa)}
}

func (d *JuniperDriver) ApplyReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry) {
	applyCommonReplyAttributes(pkt, policy, reg)
	if policy.UploadKbps > 0 {
		pkt.AddVSAString(dict.VendorUnisphere, 10, fmt.Sprintf("pol-%dk-in", policy.UploadKbps))
	}
	if policy.DownloadKbps > 0 {
		pkt.AddVSAString(dict.VendorUnisphere, 11, fmt.Sprintf("pol-%dk-out", policy.DownloadKbps))
	}
}

// AccelPPPDriver formats Roaring-Penguin / accel-ppp speed limits (Vendor 10055).
type AccelPPPDriver struct{ *GenericDriver }

func NewAccelPPPDriver(coa *radius.CoAClient) *AccelPPPDriver {
	return &AccelPPPDriver{GenericDriver: NewGenericDriver("accel_ppp", coa)}
}

func (d *AccelPPPDriver) ApplyReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry) {
	applyCommonReplyAttributes(pkt, policy, reg)
	if policy.UploadKbps > 0 {
		pkt.AddVSAUint32(dict.VendorRoaringPen, 1, uint32(policy.UploadKbps))
	}
	if policy.DownloadKbps > 0 {
		pkt.AddVSAUint32(dict.VendorRoaringPen, 2, uint32(policy.DownloadKbps))
	}
}

// WISPrDriver covers CoovaChilli, pfSense, OpenVPN, Ocserv, and WireGuard (WISPr + ChilliSpot VSAs).
type WISPrDriver struct{ *GenericDriver }

func NewWISPrDriver(vendor string, coa *radius.CoAClient) *WISPrDriver {
	return &WISPrDriver{GenericDriver: NewGenericDriver(vendor, coa)}
}

func (d *WISPrDriver) ApplyReplyAttributes(pkt *radius.Packet, policy AccessPolicy, reg *dict.Registry) {
	d.GenericDriver.ApplyReplyAttributes(pkt, policy, reg)
	if policy.RemainingBytes > 0 && policy.RemainingBytes <= 0xFFFFFFFF {
		pkt.AddVSAUint32(dict.VendorChilliSpot, 3, uint32(policy.RemainingBytes))
	}
}
