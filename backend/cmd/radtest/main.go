package main

import (
	"crypto/md5"
	"crypto/rand"
	"flag"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
)

// radtest simulates a real MikroTik / VPN RAS sending PAP, CHAP, or MS-CHAPv2 Auth
// and Accounting Start / Interim-Update / Stop UDP packets to IBS-Next.
func main() {
	host := flag.String("host", "127.0.0.1", "RADIUS server host")
	authPort := flag.Int("auth-port", 1812, "RADIUS auth UDP port")
	acctPort := flag.Int("acct-port", 1813, "RADIUS acct UDP port")
	secret := flag.String("secret", "testing123", "RADIUS shared secret")
	user := flag.String("user", "demo_vpn", "Username")
	pass := flag.String("pass", "demo1234", "Password")
	method := flag.String("method", "mschapv2", "Auth method: pap | chap | mschapv2")
	mode := flag.String("mode", "auth", "Mode: auth | acct-start | acct-interim | acct-stop | full")
	sessID := flag.String("session", "mt-l2tp-001", "Acct-Session-Id")
	framedIP := flag.String("ip", "10.100.0.42", "Framed-IP-Address")
	inMB := flag.Int64("in-mb", 10, "Input (upload) megabytes for acct")
	outMB := flag.Int64("out-mb", 50, "Output (download) megabytes for acct")
	durSec := flag.Uint("dur", 120, "Acct-Session-Time seconds")
	flag.Parse()

	switch strings.ToLower(*mode) {
	case "auth":
		runAuth(*host, *authPort, *secret, *user, *pass, *method)
	case "acct-start":
		runAcct(*host, *acctPort, *secret, *user, *sessID, *framedIP, dict.AcctStatusStart, 0, 0, 0)
	case "acct-interim":
		runAcct(*host, *acctPort, *secret, *user, *sessID, *framedIP, dict.AcctStatusInterimUpdate, *inMB*1024*1024, *outMB*1024*1024, uint32(*durSec))
	case "acct-stop":
		runAcct(*host, *acctPort, *secret, *user, *sessID, *framedIP, dict.AcctStatusStop, *inMB*1024*1024, *outMB*1024*1024, uint32(*durSec))
	case "full":
		if runAuth(*host, *authPort, *secret, *user, *pass, *method) {
			runAcct(*host, *acctPort, *secret, *user, *sessID, *framedIP, dict.AcctStatusStart, 0, 0, 0)
			time.Sleep(300 * time.Millisecond)
			runAcct(*host, *acctPort, *secret, *user, *sessID, *framedIP, dict.AcctStatusInterimUpdate, *inMB*1024*1024, *outMB*1024*1024, uint32(*durSec))
			time.Sleep(300 * time.Millisecond)
			runAcct(*host, *acctPort, *secret, *user, *sessID, *framedIP, dict.AcctStatusStop, *inMB*1024*1024, *outMB*1024*1024, uint32(*durSec+30))
		}
	default:
		log.Fatalf("unknown mode: %s", *mode)
	}
}

func runAuth(host string, port int, secret, user, pass, method string) bool {
	var reqAuth [16]byte
	_, _ = rand.Read(reqAuth[:])
	pkt := &radius.Packet{
		Code:          radius.CodeAccessRequest,
		Identifier:    1,
		Authenticator: reqAuth,
		Secret:        []byte(secret),
	}
	pkt.AddString(dict.AttrUserName, user)
	_ = pkt.AddIPv4(dict.AttrNASIPAddress, "127.0.0.1")
	pkt.AddString(dict.AttrNASIdentifier, "MikroTik-Core-01")
	pkt.AddString(dict.AttrNASPortID, "l2tp-in1")
	pkt.AddString(dict.AttrCallingStationID, "198.51.100.25")

	switch strings.ToLower(method) {
	case "pap":
		pkt.AddAttr(dict.AttrUserPassword, radius.EncryptPAPPassword(pass, []byte(secret), reqAuth))
	case "chap":
		ch := make([]byte, 16)
		_, _ = rand.Read(ch)
		chapID := byte(7)
		h := md5.New()
		h.Write([]byte{chapID})
		h.Write([]byte(pass))
		h.Write(ch)
		chapPass := append([]byte{chapID}, h.Sum(nil)...)
		pkt.AddAttr(dict.AttrCHAPChallenge, ch)
		pkt.AddAttr(dict.AttrCHAPPassword, chapPass)
	case "mschapv2":
		ch, resp2, err := radius.BuildMSCHAPv2ClientResponse(user, pass, 9)
		if err != nil {
			log.Fatalf("MS-CHAPv2 build failed: %v", err)
		}
		pkt.AddVSA(dict.VendorMicrosoft, 11, ch)
		pkt.AddVSA(dict.VendorMicrosoft, 25, resp2)
	default:
		log.Fatalf("unknown auth method: %s", method)
	}

	resp := exchangeUDP(fmt.Sprintf("%s:%d", host, port), pkt)
	if resp.Code == radius.CodeAccessAccept {
		fmt.Printf("[OK] Access-Accept (method=%s)\n", strings.ToUpper(method))
		if rl, ok := resp.GetVSA(dict.VendorMikroTik, 8); ok {
			fmt.Printf("  Mikrotik-Rate-Limit   = %s\n", string(rl))
		}
		if st := resp.GetUint32(dict.AttrSessionTimeout); st > 0 {
			fmt.Printf("  Session-Timeout       = %d sec\n", st)
		}
		if pool := resp.GetString(dict.AttrFramedPool); pool != "" {
			fmt.Printf("  Framed-Pool           = %s\n", pool)
		}
		if s2, ok := resp.GetVSA(dict.VendorMicrosoft, 26); ok {
			fmt.Printf("  MS-CHAP2-Success      = %s\n", string(s2[1:]))
		}
		if _, ok := resp.GetVSA(dict.VendorMicrosoft, 16); ok {
			fmt.Printf("  MS-MPPE-Send/Recv-Key = PRESENT (128-bit encrypted)\n")
		}
		return true
	}
	fmt.Printf("[REJECT] Access-Reject (code=%d) Reply-Message=%q\n", resp.Code, resp.GetString(dict.AttrReplyMessage))
	return false
}

func runAcct(host string, port int, secret, user, sessID, framedIP string, status uint32, inBytes, outBytes int64, dur uint32) {
	pkt := &radius.Packet{
		Code:       radius.CodeAccountingRequest,
		Identifier: uint8(status + 10),
		Secret:     []byte(secret),
	}
	pkt.AddUint32(dict.AttrAcctStatusType, status)
	pkt.AddString(dict.AttrUserName, user)
	pkt.AddString(dict.AttrAcctSessionID, sessID)
	_ = pkt.AddIPv4(dict.AttrNASIPAddress, "127.0.0.1")
	_ = pkt.AddIPv4(dict.AttrFramedIPAddress, framedIP)
	pkt.AddString(dict.AttrNASPortID, "l2tp-in1")
	pkt.AddString(dict.AttrCallingStationID, "198.51.100.25")
	pkt.AddUint32(dict.AttrAcctSessionTime, dur)
	pkt.AddUint32(dict.AttrAcctInputOctets, uint32(uint64(inBytes)&0xFFFFFFFF))
	pkt.AddUint32(dict.AttrAcctInputGigawords, uint32(uint64(inBytes)>>32))
	pkt.AddUint32(dict.AttrAcctOutputOctets, uint32(uint64(outBytes)&0xFFFFFFFF))
	pkt.AddUint32(dict.AttrAcctOutputGigawords, uint32(uint64(outBytes)>>32))
	if status == dict.AcctStatusStop {
		pkt.AddUint32(dict.AttrAcctTerminateCause, 1) // User-Request
	}

	resp := exchangeUDP(fmt.Sprintf("%s:%d", host, port), pkt)
	fmt.Printf("[ACCT] status=%d -> response code=%d (Accounting-Response=5)\n", status, resp.Code)
}

func exchangeUDP(addr string, pkt *radius.Packet) *radius.Packet {
	raw, err := pkt.Encode()
	if err != nil {
		log.Fatalf("encode failed: %v", err)
	}
	conn, err := net.DialTimeout("udp", addr, 3*time.Second)
	if err != nil {
		log.Fatalf("dial %s: %v", addr, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := conn.Write(raw); err != nil {
		log.Fatalf("write: %v", err)
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		log.Fatalf("read response from %s: %v", addr, err)
	}
	resp, err := radius.ParsePacket(buf[:n], pkt.Secret)
	if err != nil {
		log.Fatalf("parse response: %v", err)
	}
	return resp
}
