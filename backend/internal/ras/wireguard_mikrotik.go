package ras

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/ibs-next/backend/internal/models"
	"golang.org/x/crypto/curve25519"
)

// WGKeyPair holds a standard WireGuard Curve25519 Base64 keypair.
type WGKeyPair struct {
	PrivateKey string
	PublicKey  string
}

// WGPeerProvisionResult contains all fields required to generate a client WireGuard .conf.
type WGPeerProvisionResult struct {
	InterfaceName   string
	ServerPublicKey string
	ListenPort      int
	ClientPrivate   string
	ClientPublic    string
	ClientAddress   string
}

// GenerateWGKeyPair generates a valid Curve25519 WireGuard private & public key pair (Base64).
func GenerateWGKeyPair() (*WGKeyPair, error) {
	var priv [32]byte
	if _, err := rand.Read(priv[:]); err != nil {
		return nil, err
	}
	// Standard WireGuard clamping
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64

	pub, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		return nil, err
	}
	return &WGKeyPair{
		PrivateKey: base64.StdEncoding.EncodeToString(priv[:]),
		PublicKey:  base64.StdEncoding.EncodeToString(pub),
	}, nil
}

// DeriveWGPublicKey computes the WireGuard Base64 public key from a Base64 private key.
func DeriveWGPublicKey(privB64 string) (string, error) {
	privBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(privB64))
	if err != nil || len(privBytes) != 32 {
		return "", fmt.Errorf("invalid WireGuard private key")
	}
	pub, err := curve25519.X25519(privBytes, curve25519.Basepoint)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(pub), nil
}

// ProvisionMikroTikWireGuardPeer automatically ensures a WireGuard peer exists on a RouterOS v7+
// MikroTik RAS for the given subscriber username, reads the router's WireGuard public-key & listen-port,
// allocates a free /32 IP from wg_subnet (default 10.66.66.0/24), and returns a complete client config bundle.
func ProvisionMikroTikWireGuardPeer(
	ctx context.Context,
	dev *models.RASDevice,
	username string,
	existingPrivKey string,
	existingAddr string,
) (*WGPeerProvisionResult, error) {
	if dev == nil {
		return nil, fmt.Errorf("nil RAS device")
	}
	apiHost := strings.TrimSpace(dev.APIHost)
	if apiHost == "" {
		apiHost = strings.TrimSpace(dev.IPAddress)
	}
	if apiHost == "" || strings.TrimSpace(dev.APIUsername) == "" {
		return nil, fmt.Errorf("MikroTik RouterOS API credentials not configured on RAS %s", dev.Name)
	}

	cli, err := DialRouterOS(ctx, apiHost, dev.APIPort, dev.APIUseTLS, dev.APIUsername, dev.APIPassword)
	if err != nil {
		return nil, err
	}
	defer cli.Close()

	// 1. Discover target WireGuard interface on MikroTik
	ifaces, err := cli.Run("/interface/wireguard/print")
	if err != nil {
		return nil, fmt.Errorf("failed to list WireGuard interfaces on MikroTik: %w", err)
	}
	if len(ifaces) == 0 {
		return nil, fmt.Errorf("no WireGuard interface found on MikroTik %s (requires RouterOS v7+)", dev.Name)
	}

	wantedIface := ""
	if dev.CustomAttributes != nil {
		wantedIface = strings.TrimSpace(dev.CustomAttributes["wg_interface"])
	}
	var chosen map[string]string
	for _, row := range ifaces {
		if wantedIface != "" && strings.EqualFold(row["name"], wantedIface) {
			chosen = row
			break
		}
		if chosen == nil && row["disabled"] != "true" {
			chosen = row
		}
	}
	if chosen == nil {
		chosen = ifaces[0]
	}

	ifaceName := chosen["name"]
	serverPubKey := strings.TrimSpace(chosen["public-key"])
	listenPort, _ := strconv.Atoi(chosen["listen-port"])
	if listenPort <= 0 {
		listenPort = 51820
	}

	// 2. Prepare client keypair (reuse existing if valid)
	privKey := strings.TrimSpace(existingPrivKey)
	pubKey := ""
	if privKey != "" {
		if derived, err := DeriveWGPublicKey(privKey); err == nil {
			pubKey = derived
		} else {
			privKey = ""
		}
	}
	if privKey == "" {
		kp, err := GenerateWGKeyPair()
		if err != nil {
			return nil, err
		}
		privKey = kp.PrivateKey
		pubKey = kp.PublicKey
	}

	// 3. List existing peers on this interface to reuse or avoid IP collisions
	peers, err := cli.Run("/interface/wireguard/peers/print", "?interface="+ifaceName)
	if err != nil {
		return nil, fmt.Errorf("failed to list WireGuard peers on MikroTik: %w", err)
	}

	peerComment := "sibvpn:" + strings.ToLower(strings.TrimSpace(username))
	usedIPs := make(map[string]bool)
	var matchedPeer map[string]string
	for _, p := range peers {
		if addr := strings.TrimSpace(p["allowed-address"]); addr != "" {
			for _, part := range strings.Split(addr, ",") {
				ipStr := strings.Split(strings.TrimSpace(part), "/")[0]
				usedIPs[ipStr] = true
			}
		}
		if strings.EqualFold(strings.TrimSpace(p["comment"]), peerComment) ||
			strings.TrimSpace(p["public-key"]) == pubKey {
			matchedPeer = p
		}
	}

	if matchedPeer != nil {
		peerID := matchedPeer[".id"]
		assignedAddr := strings.TrimSpace(matchedPeer["allowed-address"])
		if assignedAddr == "" {
			assignedAddr = existingAddr
		}
		// Ensure peer is enabled and public-key matches
		if peerID != "" && (matchedPeer["disabled"] == "true" || strings.TrimSpace(matchedPeer["public-key"]) != pubKey) {
			_, _ = cli.Run(
				"/interface/wireguard/peers/set",
				"=.id="+peerID,
				"=public-key="+pubKey,
				"=disabled=no",
			)
		}
		return &WGPeerProvisionResult{
			InterfaceName:   ifaceName,
			ServerPublicKey: serverPubKey,
			ListenPort:      listenPort,
			ClientPrivate:   privKey,
			ClientPublic:    pubKey,
			ClientAddress:   ensureCIDR32(assignedAddr),
		}, nil
	}

	// 4. Allocate free IP from wg_subnet (default 10.66.66.0/24)
	subnet := "10.66.66.0/24"
	if dev.CustomAttributes != nil && strings.TrimSpace(dev.CustomAttributes["wg_subnet"]) != "" {
		subnet = strings.TrimSpace(dev.CustomAttributes["wg_subnet"])
	}
	clientAddr := strings.TrimSpace(existingAddr)
	if clientAddr == "" || usedIPs[strings.Split(clientAddr, "/")[0]] {
		alloc, err := AllocateFreeWGIP(subnet, usedIPs)
		if err != nil {
			return nil, err
		}
		clientAddr = alloc
	}
	clientAddr = ensureCIDR32(clientAddr)

	// 5. Add peer to MikroTik RouterOS v7
	_, err = cli.Run(
		"/interface/wireguard/peers/add",
		"=interface="+ifaceName,
		"=public-key="+pubKey,
		"=allowed-address="+clientAddr,
		"=comment="+peerComment,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to add WireGuard peer on MikroTik: %w", err)
	}

	return &WGPeerProvisionResult{
		InterfaceName:   ifaceName,
		ServerPublicKey: serverPubKey,
		ListenPort:      listenPort,
		ClientPrivate:   privKey,
		ClientPublic:    pubKey,
		ClientAddress:   clientAddr,
	}, nil
}

// SetMikroTikWireGuardPeerDisabled enables or disables a subscriber's WireGuard peer on MikroTik.
func SetMikroTikWireGuardPeerDisabled(ctx context.Context, dev *models.RASDevice, username string, disabled bool) error {
	if dev == nil || strings.TrimSpace(dev.APIUsername) == "" {
		return nil
	}
	apiHost := strings.TrimSpace(dev.APIHost)
	if apiHost == "" {
		apiHost = strings.TrimSpace(dev.IPAddress)
	}
	if apiHost == "" {
		return nil
	}
	cli, err := DialRouterOS(ctx, apiHost, dev.APIPort, dev.APIUseTLS, dev.APIUsername, dev.APIPassword)
	if err != nil {
		return err
	}
	defer cli.Close()

	peerComment := "sibvpn:" + strings.ToLower(strings.TrimSpace(username))
	peers, err := cli.Run("/interface/wireguard/peers/print", "?comment="+peerComment)
	if err != nil {
		return err
	}
	flag := "no"
	if disabled {
		flag = "yes"
	}
	for _, p := range peers {
		if id := p[".id"]; id != "" {
			_, _ = cli.Run("/interface/wireguard/peers/set", "=.id="+id, "=disabled="+flag)
		}
	}
	return nil
}

// AllocateFreeWGIP returns the first unused host /32 IP in the given IPv4 CIDR (skipping .0 and .1 gateway).
func AllocateFreeWGIP(cidr string, usedIPs map[string]bool) (string, error) {
	_, ipNet, err := net.ParseCIDR(cidr)
	if err != nil {
		return "", fmt.Errorf("invalid wg_subnet CIDR %q: %w", cidr, err)
	}
	ip4 := ipNet.IP.To4()
	if ip4 == nil {
		return "", fmt.Errorf("wg_subnet must be IPv4")
	}
	base := uint32(ip4[0])<<24 | uint32(ip4[1])<<16 | uint32(ip4[2])<<8 | uint32(ip4[3])
	ones, bits := ipNet.Mask.Size()
	hostCount := uint32(1) << uint(bits-ones)
	if hostCount < 4 {
		return "", fmt.Errorf("wg_subnet too small: %s", cidr)
	}
	// Skip network (.0), gateway (.1), and broadcast (last)
	for offset := uint32(2); offset < hostCount-1; offset++ {
		cand := base + offset
		ipStr := fmt.Sprintf("%d.%d.%d.%d", (cand>>24)&0xFF, (cand>>16)&0xFF, (cand>>8)&0xFF, cand&0xFF)
		if !usedIPs[ipStr] {
			return ipStr + "/32", nil
		}
	}
	return "", fmt.Errorf("no free IP left in WireGuard subnet %s", cidr)
}

func ensureCIDR32(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "10.66.66.2/32"
	}
	if strings.Contains(addr, "/") {
		return addr
	}
	return addr + "/32"
}
