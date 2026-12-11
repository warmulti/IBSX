package radius

import (
	"bytes"
	"crypto/des"
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"

	"github.com/ibs-next/backend/internal/radius/dict"
)

// VerifyCHAP verifies RFC 2865 CHAP-Password against the user's plaintext password.
func VerifyCHAP(chapPass []byte, challenge []byte, plainPassword string) bool {
	if len(chapPass) != 17 {
		return false
	}
	chapID := chapPass[0]
	h := md5.New()
	h.Write([]byte{chapID})
	h.Write([]byte(plainPassword))
	h.Write(challenge)
	return bytes.Equal(h.Sum(nil), chapPass[1:17])
}

// MSCHAPv2Result holds the authentication response and derived MPPE encryption keys.
type MSCHAPv2Result struct {
	SuccessAttr []byte // MS-CHAP2-Success (Ident + "S=<40 hex>")
	SendKey     []byte // Encrypted MS-MPPE-Send-Key (RFC 2548)
	RecvKey     []byte // Encrypted MS-MPPE-Recv-Key (RFC 2548)
}

// VerifyMSCHAPv2 validates RFC 2759 MS-CHAPv2 (used by MikroTik PPTP, L2TP, SSTP)
// and derives the RFC 2548/3079 128-bit MPPE Send/Recv keys.
func VerifyMSCHAPv2(username, plainPassword string, authChallenge, chap2Response []byte, reqAuth [16]byte, secret []byte) (*MSCHAPv2Result, error) {
	if len(authChallenge) != 16 {
		return nil, errors.New("invalid MS-CHAP-Challenge length")
	}
	if len(chap2Response) != 50 {
		return nil, errors.New("invalid MS-CHAP2-Response length")
	}

	ident := chap2Response[0]
	// chap2Response[1] = flags
	peerChallenge := chap2Response[2:18]
	// chap2Response[18:26] = reserved zeros
	ntResponse := chap2Response[26:50]

	// Strip Windows domain prefix if present (DOMAIN\user -> user)
	cleanUser := username
	if idx := strings.LastIndex(cleanUser, `\`); idx >= 0 {
		cleanUser = cleanUser[idx+1:]
	}

	ntHash := ntPasswordHash(plainPassword)
	challengeHash := mschapv2ChallengeHash(peerChallenge, authChallenge, cleanUser)
	expectedNTResp, err := challengeResponse(challengeHash, ntHash)
	if err != nil {
		return nil, err
	}

	if !bytes.Equal(expectedNTResp, ntResponse) {
		return nil, errors.New("MS-CHAPv2 password mismatch")
	}

	// Generate Authenticator Response ("S=...") per RFC 2759 §8.7
	ntHashHash := md4Sum(ntHash)
	authResp := generateAuthenticatorResponse(ntHashHash, ntResponse, peerChallenge, authChallenge, cleanUser)
	successPayload := append([]byte{ident}, []byte(authResp)...)

	// Derive 128-bit MPPE Send/Recv keys per RFC 3079 §3.3
	masterKey := getMasterKey(ntHashHash, ntResponse)
	// For server (RADIUS): SendKey is Server-to-Client (isServer=true, isSend=true),
	// RecvKey is Client-to-Server (isServer=true, isSend=false).
	sendPlain := getAsymmetricStartKey(masterKey, 16, true, true)
	recvPlain := getAsymmetricStartKey(masterKey, 16, false, true)

	encSend := encryptMPPEKey(sendPlain, secret, reqAuth)
	encRecv := encryptMPPEKey(recvPlain, secret, reqAuth)

	return &MSCHAPv2Result{
		SuccessAttr: successPayload,
		SendKey:     encSend,
		RecvKey:     encRecv,
	}, nil
}

// BuildMSCHAPv2ClientResponse builds MS-CHAP-Challenge + MS-CHAP2-Response for our radtest simulator.
func BuildMSCHAPv2ClientResponse(username, plainPassword string, ident uint8) (authChallenge []byte, chap2Resp []byte, err error) {
	authChallenge = make([]byte, 16)
	peerChallenge := make([]byte, 16)
	_, _ = rand.Read(authChallenge)
	_, _ = rand.Read(peerChallenge)

	ntHash := ntPasswordHash(plainPassword)
	cHash := mschapv2ChallengeHash(peerChallenge, authChallenge, username)
	ntResp, err := challengeResponse(cHash, ntHash)
	if err != nil {
		return nil, nil, err
	}

	chap2Resp = make([]byte, 50)
	chap2Resp[0] = ident
	chap2Resp[1] = 0
	copy(chap2Resp[2:18], peerChallenge)
	copy(chap2Resp[26:50], ntResp)
	return authChallenge, chap2Resp, nil
}

// AttachMSCHAPv2Reply adds MS-CHAP2-Success and MPPE encryption attributes to Access-Accept.
func AttachMSCHAPv2Reply(reply *Packet, res *MSCHAPv2Result) {
	reply.AddVSA(dict.VendorMicrosoft, 26, res.SuccessAttr) // MS-CHAP2-Success
	reply.AddVSAUint32(dict.VendorMicrosoft, 7, 1)          // MS-MPPE-Encryption-Policy: Allowed (1)
	reply.AddVSAUint32(dict.VendorMicrosoft, 8, 6)          // MS-MPPE-Encryption-Types: RC4-40 & RC4-128 (6)
	reply.AddVSA(dict.VendorMicrosoft, 16, res.SendKey)     // MS-MPPE-Send-Key
	reply.AddVSA(dict.VendorMicrosoft, 17, res.RecvKey)     // MS-MPPE-Recv-Key
}

func ntPasswordHash(password string) []byte {
	u16 := utf16.Encode([]rune(password))
	b := make([]byte, len(u16)*2)
	for i, v := range u16 {
		binary.LittleEndian.PutUint16(b[i*2:], v)
	}
	return md4Sum(b)
}

func mschapv2ChallengeHash(peerChallenge, authChallenge []byte, username string) []byte {
	h := sha1.New()
	h.Write(peerChallenge)
	h.Write(authChallenge)
	h.Write([]byte(username))
	return h.Sum(nil)[:8]
}

func challengeResponse(challenge, pwHash []byte) ([]byte, error) {
	zHash := make([]byte, 21)
	copy(zHash, pwHash)
	out := make([]byte, 24)
	for i := 0; i < 3; i++ {
		if err := desEncrypt(challenge, zHash[i*7:(i+1)*7], out[i*8:(i+1)*8]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func desEncrypt(clear8, key7, out8 []byte) error {
	key8 := expandDESKey(key7)
	block, err := des.NewCipher(key8)
	if err != nil {
		return err
	}
	block.Encrypt(out8, clear8)
	return nil
}

func expandDESKey(k []byte) []byte {
	out := make([]byte, 8)
	out[0] = k[0] & 0xfe
	out[1] = ((k[0] << 7) | (k[1] >> 1)) & 0xfe
	out[2] = ((k[1] << 6) | (k[2] >> 2)) & 0xfe
	out[3] = ((k[2] << 5) | (k[3] >> 3)) & 0xfe
	out[4] = ((k[3] << 4) | (k[4] >> 4)) & 0xfe
	out[5] = ((k[4] << 3) | (k[5] >> 5)) & 0xfe
	out[6] = ((k[5] << 2) | (k[6] >> 6)) & 0xfe
	out[7] = (k[6] << 1) & 0xfe
	return out
}

func generateAuthenticatorResponse(ntHashHash, ntResponse, peerChallenge, authChallenge []byte, username string) string {
	magic1 := []byte("Magic server to client signing constant")
	magic2 := []byte("Pad to make it do more than one iteration")

	h := sha1.New()
	h.Write(ntHashHash)
	h.Write(ntResponse)
	h.Write(magic1)
	digest := h.Sum(nil)

	cHash := mschapv2ChallengeHash(peerChallenge, authChallenge, username)

	h2 := sha1.New()
	h2.Write(digest)
	h2.Write(cHash)
	h2.Write(magic2)
	return fmt.Sprintf("S=%s", strings.ToUpper(hex.EncodeToString(h2.Sum(nil))))
}

func getMasterKey(ntHashHash, ntResponse []byte) []byte {
	magic1 := []byte("This is the MPPE Master Key")
	h := sha1.New()
	h.Write(ntHashHash)
	h.Write(ntResponse)
	h.Write(magic1)
	return h.Sum(nil)[:16]
}

func getAsymmetricStartKey(masterKey []byte, sessionKeyLen int, isSend, isServer bool) []byte {
	var magic []byte
	if isSend {
		if isServer {
			magic = []byte("On the server side, this is the send key; on the client side, it is the receive key.")
		} else {
			magic = []byte("On the client side, this is the send key; on the server side, it is the receive key.")
		}
	} else {
		if isServer {
			magic = []byte("On the client side, this is the send key; on the server side, it is the receive key.")
		} else {
			magic = []byte("On the server side, this is the send key; on the client side, it is the receive key.")
		}
	}
	pad1 := bytes.Repeat([]byte{0x00}, 40)
	pad2 := bytes.Repeat([]byte{0xf2}, 40)

	h := sha1.New()
	h.Write(masterKey)
	h.Write(pad1)
	h.Write(magic)
	h.Write(pad2)
	return h.Sum(nil)[:sessionKeyLen]
}

// encryptMPPEKey implements RFC 2548 §2.4.2 Salt-Encryption for MS-MPPE-Send/Recv-Key.
func encryptMPPEKey(key, secret []byte, reqAuth [16]byte) []byte {
	var salt [2]byte
	_, _ = rand.Read(salt[:])
	salt[0] |= 0x80 // RFC 2548 requires MSB of salt to be 1

	// Plaintext = 1 byte key length + key + zero padding to 16-byte multiple
	plainLen := 1 + len(key)
	paddedLen := ((plainLen + 15) / 16) * 16
	plain := make([]byte, paddedLen)
	plain[0] = uint8(len(key))
	copy(plain[1:], key)

	out := make([]byte, 2+paddedLen)
	out[0] = salt[0]
	out[1] = salt[1]

	// First block: b(1) = MD5(S + R + A)
	h := md5.New()
	h.Write(secret)
	h.Write(reqAuth[:])
	h.Write(salt[:])
	b := h.Sum(nil)

	for i := 0; i < paddedLen; i += 16 {
		if i > 0 {
			h = md5.New()
			h.Write(secret)
			h.Write(out[2+i-16 : 2+i])
			b = h.Sum(nil)
		}
		for j := 0; j < 16; j++ {
			out[2+i+j] = plain[i+j] ^ b[j]
		}
	}
	return out
}

// Pure-Go RFC 1320 MD4 implementation (for MS-CHAPv2 NT-Hash without deprecated stdlib dependency).
func md4Sum(msg []byte) []byte {
	var a, b, c, d uint32 = 0x67452301, 0xefcdab89, 0x98badcfe, 0x10325476

	ml := uint64(len(msg)) * 8
	buf := make([]byte, len(msg)+1)
	copy(buf, msg)
	buf[len(msg)] = 0x80
	for len(buf)%64 != 56 {
		buf = append(buf, 0)
	}
	var lenBuf [8]byte
	binary.LittleEndian.PutUint64(lenBuf[:], ml)
	buf = append(buf, lenBuf[:]...)

	rotl := func(x uint32, n uint) uint32 { return (x << n) | (x >> (32 - n)) }

	for offset := 0; offset < len(buf); offset += 64 {
		var x [16]uint32
		for i := 0; i < 16; i++ {
			x[i] = binary.LittleEndian.Uint32(buf[offset+i*4 : offset+(i+1)*4])
		}
		aa, bb, cc, dd := a, b, c, d

		// Round 1
		r1 := func(a, b, c, d, xk uint32, s uint) uint32 {
			return rotl(a+((b&c)|(^b&d))+xk, s)
		}
		for i := 0; i < 16; i += 4 {
			a = r1(a, b, c, d, x[i], 3)
			d = r1(d, a, b, c, x[i+1], 7)
			c = r1(c, d, a, b, x[i+2], 11)
			b = r1(b, c, d, a, x[i+3], 19)
		}

		// Round 2
		r2 := func(a, b, c, d, xk uint32, s uint) uint32 {
			return rotl(a+((b&c)|(b&d)|(c&d))+xk+0x5a827999, s)
		}
		for i := 0; i < 4; i++ {
			a = r2(a, b, c, d, x[i], 3)
			d = r2(d, a, b, c, x[i+4], 5)
			c = r2(c, d, a, b, x[i+8], 9)
			b = r2(b, c, d, a, x[i+12], 13)
		}

		// Round 3
		r3 := func(a, b, c, d, xk uint32, s uint) uint32 {
			return rotl(a+(b^c^d)+xk+0x6ed9eba1, s)
		}
		order := [4]int{0, 2, 1, 3}
		for _, i := range order {
			a = r3(a, b, c, d, x[i], 3)
			d = r3(d, a, b, c, x[i+8], 9)
			c = r3(c, d, a, b, x[i+4], 11)
			b = r3(b, c, d, a, x[i+12], 15)
		}

		a += aa
		b += bb
		c += cc
		d += dd
	}

	out := make([]byte, 16)
	binary.LittleEndian.PutUint32(out[0:4], a)
	binary.LittleEndian.PutUint32(out[4:8], b)
	binary.LittleEndian.PutUint32(out[8:12], c)
	binary.LittleEndian.PutUint32(out[12:16], d)
	return out
}
