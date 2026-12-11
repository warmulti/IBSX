package billing_test

import (
	"context"
	"crypto/rand"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ibs-next/backend/internal/billing"
	"github.com/ibs-next/backend/internal/models"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
)

func TestEndToEndRADIUSAndBillingFlow(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Start mock UDP CoA/PoD NAS receiver
	coaConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen mock CoA: %v", err)
	}
	defer coaConn.Close()
	coaPort := coaConn.LocalAddr().(*net.UDPAddr).Port

	var disconnectCount int32
	go func() {
		buf := make([]byte, 4096)
		for {
			n, addr, err := coaConn.ReadFrom(buf)
			if err != nil {
				return
			}
			pkt, err := radius.ParsePacket(buf[:n], []byte("testing123"))
			if err != nil {
				continue
			}
			if pkt.Code == radius.CodeDisconnectRequest {
				atomic.AddInt32(&disconnectCount, 1)
				ack := pkt.Response(radius.CodeDisconnectACK)
				if raw, err := ack.Encode(); err == nil {
					_, _ = coaConn.WriteTo(raw, addr)
				}
			} else if pkt.Code == radius.CodeCoARequest {
				ack := pkt.Response(radius.CodeCoAACK)
				if raw, err := ack.Encode(); err == nil {
					_, _ = coaConn.WriteTo(raw, addr)
				}
			}
		}
	}()

	// 2. Boot MemoryStore + Dict + RAS Manager + Billing Engine + real UDP RADIUS Server
	repo := store.NewMemoryStore("admin", "admin123")
	rasList, _ := repo.ListRAS(ctx)
	rasDev := rasList[0]
	rasDev.CoAPort = coaPort
	rasDev.CoAEnabled = true
	_ = repo.UpdateRAS(ctx, rasDev)

	reg := dict.NewRegistry()
	coaClient := radius.NewCoAClient(2 * time.Second)
	rasMgr := ras.NewManager(coaClient, reg)
	eng := billing.NewEngine(repo, rasMgr, reg)

	srv := &radius.Server{
		AuthAddr: "127.0.0.1:0",
		AcctAddr: "127.0.0.1:0",
		Resolver: eng,
		Handler:  eng,
	}
	if err := srv.Start(ctx); err != nil {
		t.Fatalf("start RADIUS server: %v", err)
	}
	authAddr, acctAddr := srv.LocalAddrs()

	// 3. Test MS-CHAPv2 Authentication (MikroTik L2TP/PPTP/SSTP)
	var reqAuth [16]byte
	_, _ = rand.Read(reqAuth[:])
	ch, resp2, err := radius.BuildMSCHAPv2ClientResponse("demo_vpn", "demo1234", 5)
	if err != nil {
		t.Fatalf("build MS-CHAPv2: %v", err)
	}
	authReq := &radius.Packet{
		Code:          radius.CodeAccessRequest,
		Identifier:    1,
		Authenticator: reqAuth,
		Secret:        []byte("testing123"),
	}
	authReq.AddString(dict.AttrUserName, "demo_vpn")
	_ = authReq.AddIPv4(dict.AttrNASIPAddress, "127.0.0.1")
	authReq.AddVSA(dict.VendorMicrosoft, 11, ch)
	authReq.AddVSA(dict.VendorMicrosoft, 25, resp2)

	authResp := sendUDP(t, authAddr, authReq)
	if authResp.Code != radius.CodeAccessAccept {
		t.Fatalf("expected Access-Accept for MS-CHAPv2, got code=%d msg=%q", authResp.Code, authResp.GetString(dict.AttrReplyMessage))
	}
	if s2, ok := authResp.GetVSA(dict.VendorMicrosoft, 26); !ok || !strings.HasPrefix(string(s2[1:]), "S=") {
		t.Fatalf("missing valid MS-CHAP2-Success in Access-Accept")
	}
	if _, ok := authResp.GetVSA(dict.VendorMicrosoft, 16); !ok {
		t.Fatalf("missing MS-MPPE-Send-Key in Access-Accept")
	}
	if rl, ok := authResp.GetVSA(dict.VendorMikroTik, 8); !ok || !strings.Contains(string(rl), "10240k/20480k") {
		t.Fatalf("expected Mikrotik-Rate-Limit with 10240k/20480k, got %q", string(rl))
	}

	// 4. Test Wrong Password PAP Rejection
	badReq := &radius.Packet{
		Code:          radius.CodeAccessRequest,
		Identifier:    2,
		Authenticator: reqAuth,
		Secret:        []byte("testing123"),
	}
	badReq.AddString(dict.AttrUserName, "demo_vpn")
	badReq.AddAttr(dict.AttrUserPassword, radius.EncryptPAPPassword("wrongpass", []byte("testing123"), reqAuth))
	badResp := sendUDP(t, authAddr, badReq)
	if badResp.Code != radius.CodeAccessReject {
		t.Fatalf("expected Access-Reject for wrong password, got %d", badResp.Code)
	}

	// 5. Test Accounting Start + 64-bit Gigawords Interim-Update (>5GB) + Stop + CDR
	acctStart := &radius.Packet{Code: radius.CodeAccountingRequest, Identifier: 10, Secret: []byte("testing123")}
	acctStart.AddUint32(dict.AttrAcctStatusType, dict.AcctStatusStart)
	acctStart.AddString(dict.AttrUserName, "demo_vpn")
	acctStart.AddString(dict.AttrAcctSessionID, "sess-64bit-1")
	_ = acctStart.AddIPv4(dict.AttrFramedIPAddress, "10.100.0.55")
	acctStart.AddString(dict.AttrNASPortID, "l2tp-in1")
	if r := sendUDP(t, acctAddr, acctStart); r.Code != radius.CodeAccountingResponse {
		t.Fatalf("expected Accounting-Response on Start, got %d", r.Code)
	}

	// Send 5 GiB download (1 Gigaword + 1 GiB) to verify 64-bit math
	fiveGiB := uint64(5) * 1024 * 1024 * 1024
	acctInterim := &radius.Packet{Code: radius.CodeAccountingRequest, Identifier: 11, Secret: []byte("testing123")}
	acctInterim.AddUint32(dict.AttrAcctStatusType, dict.AcctStatusInterimUpdate)
	acctInterim.AddString(dict.AttrUserName, "demo_vpn")
	acctInterim.AddString(dict.AttrAcctSessionID, "sess-64bit-1")
	acctInterim.AddString(dict.AttrNASPortID, "l2tp-in1")
	acctInterim.AddUint32(dict.AttrAcctSessionTime, 300)
	acctInterim.AddUint32(dict.AttrAcctOutputOctets, uint32(fiveGiB&0xFFFFFFFF))
	acctInterim.AddUint32(dict.AttrAcctOutputGigawords, uint32(fiveGiB>>32))
	sendUDP(t, acctAddr, acctInterim)

	sessions, _ := repo.ListActiveSessions(ctx)
	if len(sessions) != 1 || sessions[0].OutputOctets != int64(fiveGiB) {
		t.Fatalf("expected 1 active session with 5 GiB output, got %+v", sessions)
	}

	// 6. Test Quota Exhaustion Auto-Kick via RFC 5176 PoD
	smallUser := &models.User{
		Username:          "quota_test",
		PasswordPlain:     "pass123",
		Status:            "active",
		TrafficLimitBytes: 10 * 1024 * 1024, // 10 MB limit
	}
	_ = repo.CreateUser(ctx, smallUser)

	qStart := &radius.Packet{Code: radius.CodeAccountingRequest, Identifier: 20, Secret: []byte("testing123")}
	qStart.AddUint32(dict.AttrAcctStatusType, dict.AcctStatusStart)
	qStart.AddString(dict.AttrUserName, "quota_test")
	qStart.AddString(dict.AttrAcctSessionID, "sess-kick-1")
	sendUDP(t, acctAddr, qStart)

	qOver := &radius.Packet{Code: radius.CodeAccountingRequest, Identifier: 21, Secret: []byte("testing123")}
	qOver.AddUint32(dict.AttrAcctStatusType, dict.AcctStatusInterimUpdate)
	qOver.AddString(dict.AttrUserName, "quota_test")
	qOver.AddString(dict.AttrAcctSessionID, "sess-kick-1")
	qOver.AddUint32(dict.AttrAcctOutputOctets, 15*1024*1024) // 15 MB > 10 MB limit!
	sendUDP(t, acctAddr, qOver)

	// Wait briefly for async PoD Disconnect-Request to hit our mock NAS
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && atomic.LoadInt32(&disconnectCount) == 0 {
		time.Sleep(25 * time.Millisecond)
	}
	if atomic.LoadInt32(&disconnectCount) == 0 {
		t.Fatalf("expected automatic RFC 5176 PoD Disconnect-Request when quota exhausted, got 0")
	}

	// 7. Stop demo_vpn session and check CDR
	acctStop := &radius.Packet{Code: radius.CodeAccountingRequest, Identifier: 12, Secret: []byte("testing123")}
	acctStop.AddUint32(dict.AttrAcctStatusType, dict.AcctStatusStop)
	acctStop.AddString(dict.AttrUserName, "demo_vpn")
	acctStop.AddString(dict.AttrAcctSessionID, "sess-64bit-1")
	acctStop.AddString(dict.AttrNASPortID, "l2tp-in1")
	acctStop.AddUint32(dict.AttrAcctSessionTime, 360)
	acctStop.AddUint32(dict.AttrAcctOutputOctets, uint32(fiveGiB&0xFFFFFFFF))
	acctStop.AddUint32(dict.AttrAcctOutputGigawords, uint32(fiveGiB>>32))
	acctStop.AddUint32(dict.AttrAcctTerminateCause, 1)
	sendUDP(t, acctAddr, acctStop)

	cdrs, _ := repo.ListConnectionLogs(ctx, "demo_vpn", 10)
	if len(cdrs) == 0 || cdrs[0].TerminateCause != "User-Request" {
		t.Fatalf("expected CDR with User-Request, got %+v", cdrs)
	}
}

func sendUDP(t *testing.T, addr string, pkt *radius.Packet) *radius.Packet {
	t.Helper()
	raw, err := pkt.Encode()
	if err != nil {
		t.Fatalf("encode pkt: %v", err)
	}
	conn, err := net.DialTimeout("udp", addr, 2*time.Second)
	if err != nil {
		t.Fatalf("dial %s: %v", addr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write(raw); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatalf("read from %s: %v", addr, err)
	}
	resp, err := radius.ParsePacket(buf[:n], pkt.Secret)
	if err != nil {
		t.Fatalf("parse resp: %v", err)
	}
	return resp
}
