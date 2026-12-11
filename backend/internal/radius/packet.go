package radius

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"

	"github.com/ibs-next/backend/internal/radius/dict"
)

// RADIUS Packet Codes (RFC 2865, 2866, 5176).
const (
	CodeAccessRequest      uint8 = 1
	CodeAccessAccept       uint8 = 2
	CodeAccessReject       uint8 = 3
	CodeAccountingRequest  uint8 = 4
	CodeAccountingResponse uint8 = 5
	CodeAccessChallenge    uint8 = 11
	CodeDisconnectRequest  uint8 = 40
	CodeDisconnectACK      uint8 = 41
	CodeDisconnectNAK      uint8 = 42
	CodeCoARequest         uint8 = 43
	CodeCoAACK             uint8 = 44
	CodeCoANAK             uint8 = 45
)

// Attribute represents a raw RADIUS TLV attribute.
type Attribute struct {
	Type  uint8
	Value []byte
}

// Packet represents a decoded RADIUS message.
type Packet struct {
	Code          uint8
	Identifier    uint8
	Authenticator [16]byte
	Attributes    []Attribute
	Secret        []byte
}

// ParsePacket decodes a raw UDP RADIUS datagram.
func ParsePacket(data []byte, secret []byte) (*Packet, error) {
	if len(data) < 20 {
		return nil, errors.New("radius packet too short")
	}
	length := int(binary.BigEndian.Uint16(data[2:4]))
	if length < 20 || length > len(data) {
		return nil, fmt.Errorf("invalid radius packet length %d (buf %d)", length, len(data))
	}

	p := &Packet{
		Code:       data[0],
		Identifier: data[1],
		Secret:     secret,
	}
	copy(p.Authenticator[:], data[4:20])

	pos := 20
	for pos < length {
		if pos+2 > length {
			return nil, errors.New("truncated radius attribute header")
		}
		attrType := data[pos]
		attrLen := int(data[pos+1])
		if attrLen < 2 || pos+attrLen > length {
			return nil, fmt.Errorf("invalid attribute length %d at offset %d", attrLen, pos)
		}
		val := make([]byte, attrLen-2)
		copy(val, data[pos+2:pos+attrLen])
		p.Attributes = append(p.Attributes, Attribute{
			Type:  attrType,
			Value: val,
		})
		pos += attrLen
	}

	return p, nil
}

// Response creates a reply packet bound to the request's identifier, authenticator, and secret.
func (p *Packet) Response(code uint8) *Packet {
	return &Packet{
		Code:          code,
		Identifier:    p.Identifier,
		Authenticator: p.Authenticator,
		Secret:        p.Secret,
	}
}

// AddAttr appends a raw attribute.
func (p *Packet) AddAttr(attrType uint8, val []byte) {
	v := make([]byte, len(val))
	copy(v, val)
	p.Attributes = append(p.Attributes, Attribute{Type: attrType, Value: v})
}

func (p *Packet) AddString(attrType uint8, val string) {
	p.AddAttr(attrType, []byte(val))
}

func (p *Packet) AddUint32(attrType uint8, val uint32) {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, val)
	p.AddAttr(attrType, buf)
}

func (p *Packet) AddIPv4(attrType uint8, ipStr string) error {
	ip := net.ParseIP(ipStr).To4()
	if ip == nil {
		return fmt.Errorf("invalid IPv4: %s", ipStr)
	}
	p.AddAttr(attrType, ip)
	return nil
}

// AddVSA appends an RFC 2865 Vendor-Specific (26) attribute.
func (p *Packet) AddVSA(vendorID uint32, vendorType uint8, val []byte) {
	// 4 bytes Vendor-ID + 1 byte Vendor-Type + 1 byte Vendor-Length + len(val)
	buf := make([]byte, 6+len(val))
	binary.BigEndian.PutUint32(buf[0:4], vendorID)
	buf[4] = vendorType
	buf[5] = uint8(2 + len(val))
	copy(buf[6:], val)
	p.AddAttr(dict.AttrVendorSpecific, buf)
}

func (p *Packet) AddVSAString(vendorID uint32, vendorType uint8, val string) {
	p.AddVSA(vendorID, vendorType, []byte(val))
}

func (p *Packet) AddVSAUint32(vendorID uint32, vendorType uint8, val uint32) {
	buf := make([]byte, 4)
	binary.BigEndian.PutUint32(buf, val)
	p.AddVSA(vendorID, vendorType, buf)
}

// GetAttr returns the first attribute matching attrType.
func (p *Packet) GetAttr(attrType uint8) ([]byte, bool) {
	for _, a := range p.Attributes {
		if a.Type == attrType {
			return a.Value, true
		}
	}
	return nil, false
}

func (p *Packet) GetString(attrType uint8) string {
	v, ok := p.GetAttr(attrType)
	if !ok {
		return ""
	}
	return string(v)
}

func (p *Packet) GetUint32(attrType uint8) uint32 {
	v, ok := p.GetAttr(attrType)
	if !ok || len(v) < 4 {
		return 0
	}
	return binary.BigEndian.Uint32(v[:4])
}

func (p *Packet) GetIPv4(attrType uint8) string {
	v, ok := p.GetAttr(attrType)
	if !ok || len(v) != 4 {
		return ""
	}
	return net.IP(v).String()
}

// GetVSA extracts a specific Vendor-ID + Vendor-Type value from Attribute 26 entries.
func (p *Packet) GetVSA(vendorID uint32, vendorType uint8) ([]byte, bool) {
	for _, a := range p.Attributes {
		if a.Type != dict.AttrVendorSpecific || len(a.Value) < 6 {
			continue
		}
		vid := binary.BigEndian.Uint32(a.Value[0:4])
		if vid != vendorID {
			continue
		}
		pos := 4
		for pos+2 <= len(a.Value) {
			vt := a.Value[pos]
			vl := int(a.Value[pos+1])
			if vl < 2 || pos+vl > len(a.Value) {
				break
			}
			if vt == vendorType {
				out := make([]byte, vl-2)
				copy(out, a.Value[pos+2:pos+vl])
				return out, true
			}
			pos += vl
		}
	}
	return nil, false
}

// Get64BitOctets combines 32-bit Octets + 32-bit Gigawords into an accurate 64-bit byte count.
func (p *Packet) Get64BitOctets(octetsAttr, gigawordsAttr uint8) int64 {
	low := uint64(p.GetUint32(octetsAttr))
	high := uint64(p.GetUint32(gigawordsAttr))
	return int64((high << 32) | low)
}

// DecryptPAPPassword decrypts RFC 2865 User-Password (Attribute 2).
func (p *Packet) DecryptPAPPassword() (string, error) {
	enc, ok := p.GetAttr(dict.AttrUserPassword)
	if !ok {
		return "", errors.New("missing User-Password attribute")
	}
	if len(enc) == 0 || len(enc)%16 != 0 {
		return "", errors.New("invalid encrypted password length")
	}

	plain := make([]byte, len(enc))
	prev := p.Authenticator[:]
	for i := 0; i < len(enc); i += 16 {
		h := md5.New()
		h.Write(p.Secret)
		h.Write(prev)
		b := h.Sum(nil)
		for j := 0; j < 16; j++ {
			plain[i+j] = enc[i+j] ^ b[j]
		}
		prev = enc[i : i+16]
	}
	// Strip trailing null padding
	end := len(plain)
	for end > 0 && plain[end-1] == 0 {
		end--
	}
	return string(plain[:end]), nil
}

// EncryptPAPPassword encrypts a plaintext password for Access-Request (RFC 2865 §5.2).
func EncryptPAPPassword(plain string, secret []byte, reqAuth [16]byte) []byte {
	paddedLen := ((len(plain) + 15) / 16) * 16
	if paddedLen == 0 {
		paddedLen = 16
	}
	padded := make([]byte, paddedLen)
	copy(padded, plain)

	out := make([]byte, paddedLen)
	prev := reqAuth[:]
	for i := 0; i < paddedLen; i += 16 {
		h := md5.New()
		h.Write(secret)
		h.Write(prev)
		b := h.Sum(nil)
		for j := 0; j < 16; j++ {
			out[i+j] = padded[i+j] ^ b[j]
		}
		prev = out[i : i+16]
	}
	return out
}

// VerifyAccountingRequest validates the Request Authenticator of Accounting/CoA/PoD requests.
func (p *Packet) VerifyAccountingRequest(raw []byte) bool {
	if len(raw) < 20 {
		return false
	}
	length := int(binary.BigEndian.Uint16(raw[2:4]))
	if length > len(raw) {
		return false
	}
	h := md5.New()
	h.Write(raw[0:4])
	var zeros [16]byte
	h.Write(zeros[:])
	h.Write(raw[20:length])
	h.Write(p.Secret)
	sum := h.Sum(nil)
	return hmac.Equal(sum, raw[4:20])
}

// VerifyMessageAuthenticator checks RFC 2869 Message-Authenticator if present.
func (p *Packet) VerifyMessageAuthenticator(raw []byte) bool {
	length := int(binary.BigEndian.Uint16(raw[2:4]))
	if length > len(raw) {
		return false
	}
	pos := 20
	maOffset := -1
	for pos+2 <= length {
		t := raw[pos]
		l := int(raw[pos+1])
		if l < 2 || pos+l > length {
			return false
		}
		if t == dict.AttrMessageAuthenticator {
			if l != 18 {
				return false
			}
			maOffset = pos + 2
			break
		}
		pos += l
	}
	if maOffset == -1 {
		return true // Not present
	}

	tmp := make([]byte, length)
	copy(tmp, raw[:length])
	for i := 0; i < 16; i++ {
		tmp[maOffset+i] = 0
	}
	mac := hmac.New(md5.New, p.Secret)
	mac.Write(tmp)
	expected := mac.Sum(nil)
	return hmac.Equal(expected, raw[maOffset:maOffset+16])
}

// Encode serializes and signs the RADIUS packet according to its packet Code.
func (p *Packet) Encode() ([]byte, error) {
	// Include Message-Authenticator for Access-Accept/Access-Reject/Access-Challenge
	includeMA := p.Code == CodeAccessAccept || p.Code == CodeAccessReject || p.Code == CodeAccessChallenge

	attrBytes := make([]byte, 0, 256)
	maOffset := -1
	for _, a := range p.Attributes {
		if a.Type == dict.AttrMessageAuthenticator {
			continue // Will compute fresh
		}
		if len(a.Value)+2 > 255 {
			return nil, fmt.Errorf("attribute %d exceeds 253 bytes", a.Type)
		}
		attrBytes = append(attrBytes, a.Type, uint8(len(a.Value)+2))
		attrBytes = append(attrBytes, a.Value...)
	}
	if includeMA {
		maOffset = 20 + len(attrBytes) + 2
		attrBytes = append(attrBytes, dict.AttrMessageAuthenticator, 18)
		attrBytes = append(attrBytes, make([]byte, 16)...)
	}

	totalLen := 20 + len(attrBytes)
	if totalLen > 4096 {
		return nil, errors.New("radius packet exceeds 4096 bytes")
	}

	buf := make([]byte, totalLen)
	buf[0] = p.Code
	buf[1] = p.Identifier
	binary.BigEndian.PutUint16(buf[2:4], uint16(totalLen))
	copy(buf[20:], attrBytes)

	switch p.Code {
	case CodeAccessRequest:
		// Random 16-byte Request Authenticator if zero
		if isZero16(p.Authenticator) {
			_, _ = rand.Read(p.Authenticator[:])
		}
		copy(buf[4:20], p.Authenticator[:])

	case CodeAccountingRequest, CodeDisconnectRequest, CodeCoARequest:
		// Request Authenticator = MD5(Code + ID + Length + 16*0 + Attributes + Secret)
		h := md5.New()
		h.Write(buf[0:4])
		var zeros [16]byte
		h.Write(zeros[:])
		h.Write(buf[20:])
		h.Write(p.Secret)
		copy(buf[4:20], h.Sum(nil))
		copy(p.Authenticator[:], buf[4:20])

	default:
		// Response packets: Access-Accept, Access-Reject, Accounting-Response, CoA/PoD ACK/NAK
		// First compute Message-Authenticator using Request Authenticator
		copy(buf[4:20], p.Authenticator[:])
		if includeMA && maOffset > 0 {
			mac := hmac.New(md5.New, p.Secret)
			mac.Write(buf)
			copy(buf[maOffset:maOffset+16], mac.Sum(nil))
		}
		// Then compute Response Authenticator = MD5(Code + ID + Length + ReqAuth + Attributes + Secret)
		h := md5.New()
		h.Write(buf[0:4])
		h.Write(p.Authenticator[:])
		h.Write(buf[20:])
		h.Write(p.Secret)
		copy(buf[4:20], h.Sum(nil))
	}

	return buf, nil
}

func isZero16(b [16]byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}
