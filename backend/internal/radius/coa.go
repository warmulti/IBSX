package radius

import (
	"context"
	"fmt"
	"net"
	"sync/atomic"
	"time"

	"github.com/ibs-next/backend/internal/radius/dict"
)

var coaSeq uint32

// CoAClient sends RFC 5176 Disconnect-Request (PoD) and CoA-Request packets to any RAS.
type CoAClient struct {
	Timeout time.Duration
}

func NewCoAClient(timeout time.Duration) *CoAClient {
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	return &CoAClient{Timeout: timeout}
}

// DisconnectParams identifies a live session to disconnect on a NAS.
type DisconnectParams struct {
	NASIP           string
	CoAPort         int
	Secret          string
	Username        string
	AcctSessionID   string
	FramedIPAddress string
	NASPortID       string
}

// SendDisconnect sends an RFC 5176 Disconnect-Request (Packet of Disconnect / PoD).
func (c *CoAClient) SendDisconnect(ctx context.Context, p DisconnectParams) error {
	port := p.CoAPort
	if port <= 0 {
		port = 3799
	}
	req := &Packet{
		Code:       CodeDisconnectRequest,
		Identifier: uint8(atomic.AddUint32(&coaSeq, 1)),
		Secret:     []byte(p.Secret),
	}
	if p.Username != "" {
		req.AddString(dict.AttrUserName, p.Username)
	}
	if p.AcctSessionID != "" {
		req.AddString(dict.AttrAcctSessionID, p.AcctSessionID)
	}
	if p.FramedIPAddress != "" {
		_ = req.AddIPv4(dict.AttrFramedIPAddress, p.FramedIPAddress)
	}
	if p.NASPortID != "" {
		req.AddString(dict.AttrNASPortID, p.NASPortID)
	}

	resp, err := c.exchange(ctx, fmt.Sprintf("%s:%d", p.NASIP, port), req)
	if err != nil {
		return err
	}
	if resp.Code == CodeDisconnectACK {
		return nil
	}
	cause := resp.GetUint32(dict.AttrErrorCause)
	return fmt.Errorf("disconnect rejected by NAS (code=%d, error-cause=%d)", resp.Code, cause)
}

// CoAParams defines live session modification attributes (e.g., speed change / FUP).
type CoAParams struct {
	NASIP           string
	CoAPort         int
	Secret          string
	Username        string
	AcctSessionID   string
	FramedIPAddress string
	ExtraAttrs      []Attribute
	ExtraVSAs       []struct {
		VendorID uint32
		AttrID   uint8
		Value    []byte
	}
}

// SendCoA sends an RFC 5176 Change-of-Authorization request to update bandwidth or session timeout live.
func (c *CoAClient) SendCoA(ctx context.Context, p CoAParams) error {
	port := p.CoAPort
	if port <= 0 {
		port = 3799
	}
	req := &Packet{
		Code:       CodeCoARequest,
		Identifier: uint8(atomic.AddUint32(&coaSeq, 1)),
		Secret:     []byte(p.Secret),
	}
	if p.Username != "" {
		req.AddString(dict.AttrUserName, p.Username)
	}
	if p.AcctSessionID != "" {
		req.AddString(dict.AttrAcctSessionID, p.AcctSessionID)
	}
	if p.FramedIPAddress != "" {
		_ = req.AddIPv4(dict.AttrFramedIPAddress, p.FramedIPAddress)
	}
	for _, a := range p.ExtraAttrs {
		req.AddAttr(a.Type, a.Value)
	}
	for _, v := range p.ExtraVSAs {
		req.AddVSA(v.VendorID, v.AttrID, v.Value)
	}

	resp, err := c.exchange(ctx, fmt.Sprintf("%s:%d", p.NASIP, port), req)
	if err != nil {
		return err
	}
	if resp.Code == CodeCoAACK {
		return nil
	}
	cause := resp.GetUint32(dict.AttrErrorCause)
	return fmt.Errorf("CoA rejected by NAS (code=%d, error-cause=%d)", resp.Code, cause)
}

func (c *CoAClient) exchange(ctx context.Context, addr string, req *Packet) (*Packet, error) {
	raw, err := req.Encode()
	if err != nil {
		return nil, err
	}

	dialer := net.Dialer{Timeout: c.Timeout}
	conn, err := dialer.DialContext(ctx, "udp", addr)
	if err != nil {
		return nil, fmt.Errorf("dial CoA/PoD %s: %w", addr, err)
	}
	defer conn.Close()

	deadline := time.Now().Add(c.Timeout)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)

	if _, err := conn.Write(raw); err != nil {
		return nil, fmt.Errorf("send CoA/PoD: %w", err)
	}

	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, fmt.Errorf("read CoA/PoD response from %s: %w", addr, err)
	}
	return ParsePacket(buf[:n], req.Secret)
}
