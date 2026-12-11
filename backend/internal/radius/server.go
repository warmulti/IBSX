package radius

import (
	"context"
	"errors"
	"log"
	"net"
	"sync"

	"github.com/ibs-next/backend/internal/models"
)

// SecretResolver looks up the registered RAS device by source IP or NAS-Identifier.
type SecretResolver interface {
	ResolveRAS(ctx context.Context, srcIP string, nasID string) (*models.RASDevice, error)
}

// Handler processes decoded RADIUS Authentication and Accounting packets.
type Handler interface {
	HandleAuth(ctx context.Context, ras *models.RASDevice, req *Packet) *Packet
	HandleAcct(ctx context.Context, ras *models.RASDevice, req *Packet) *Packet
}

// Server runs concurrent UDP listeners for RADIUS Auth (1812) and Acct (1813).
type Server struct {
	AuthAddr string
	AcctAddr string
	Resolver SecretResolver
	Handler  Handler

	authConn net.PacketConn
	acctConn net.PacketConn
	wg       sync.WaitGroup
}

func (s *Server) Start(ctx context.Context) error {
	var err error
	s.authConn, err = net.ListenPacket("udp", s.AuthAddr)
	if err != nil {
		return err
	}
	s.acctConn, err = net.ListenPacket("udp", s.AcctAddr)
	if err != nil {
		_ = s.authConn.Close()
		return err
	}

	log.Printf("[RADIUS] Auth server listening on UDP %s", s.authConn.LocalAddr().String())
	log.Printf("[RADIUS] Acct server listening on UDP %s", s.acctConn.LocalAddr().String())

	s.wg.Add(2)
	go s.serveLoop(ctx, s.authConn, false)
	go s.serveLoop(ctx, s.acctConn, true)

	go func() {
		<-ctx.Done()
		_ = s.authConn.Close()
		_ = s.acctConn.Close()
	}()
	return nil
}

// LocalAddrs returns bound UDP addresses (useful when binding :0 in tests).
func (s *Server) LocalAddrs() (authAddr, acctAddr string) {
	if s.authConn != nil {
		authAddr = s.authConn.LocalAddr().String()
	}
	if s.acctConn != nil {
		acctAddr = s.acctConn.LocalAddr().String()
	}
	return authAddr, acctAddr
}

func (s *Server) Wait() {
	s.wg.Wait()
}

func (s *Server) serveLoop(ctx context.Context, conn net.PacketConn, isAcct bool) {
	defer s.wg.Done()
	buf := make([]byte, 4096)

	for {
		n, remoteAddr, err := conn.ReadFrom(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) || ctx.Err() != nil {
				return
			}
			log.Printf("[RADIUS] read error: %v", err)
			continue
		}

		raw := make([]byte, n)
		copy(raw, buf[:n])

		go s.processDatagram(ctx, conn, remoteAddr, raw, isAcct)
	}
}

func (s *Server) processDatagram(ctx context.Context, conn net.PacketConn, remoteAddr net.Addr, raw []byte, isAcct bool) {
	srcIP := ""
	if udpAddr, ok := remoteAddr.(*net.UDPAddr); ok {
		srcIP = udpAddr.IP.String()
	}

	// Pre-parse header/attributes without secret to read NAS-Identifier if needed
	prePkt, err := ParsePacket(raw, nil)
	if err != nil {
		log.Printf("[RADIUS] malformed packet from %s: %v", srcIP, err)
		return
	}
	nasID := prePkt.GetString(32) // NAS-Identifier

	ras, err := s.Resolver.ResolveRAS(ctx, srcIP, nasID)
	if err != nil || ras == nil || !ras.IsActive {
		log.Printf("[RADIUS] dropped packet from unauthorized/inactive RAS ip=%s nas_id=%q", srcIP, nasID)
		return
	}

	pkt, err := ParsePacket(raw, []byte(ras.RadiusSecret))
	if err != nil {
		log.Printf("[RADIUS] parse error from RAS %s: %v", ras.Name, err)
		return
	}

	if isAcct {
		if pkt.Code != CodeAccountingRequest {
			return
		}
		if !pkt.VerifyAccountingRequest(raw) {
			log.Printf("[RADIUS] invalid Accounting Request Authenticator from RAS %s (%s) - check shared secret", ras.Name, srcIP)
			return
		}
		resp := s.Handler.HandleAcct(ctx, ras, pkt)
		if resp != nil {
			if out, err := resp.Encode(); err == nil {
				_, _ = conn.WriteTo(out, remoteAddr)
			}
		}
		return
	}

	if pkt.Code != CodeAccessRequest {
		return
	}
	if !pkt.VerifyMessageAuthenticator(raw) {
		log.Printf("[RADIUS] invalid Message-Authenticator from RAS %s (%s)", ras.Name, srcIP)
		return
	}

	resp := s.Handler.HandleAuth(ctx, ras, pkt)
	if resp != nil {
		if out, err := resp.Encode(); err == nil {
			_, _ = conn.WriteTo(out, remoteAddr)
		}
	}
}
