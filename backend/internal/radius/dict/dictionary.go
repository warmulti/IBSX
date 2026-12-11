package dict

import (
	"encoding/binary"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
)

// Standard RFC 2865 / 2866 / 2869 / 5176 Attribute Types.
const (
	AttrUserName             uint8 = 1
	AttrUserPassword         uint8 = 2
	AttrCHAPPassword         uint8 = 3
	AttrNASIPAddress         uint8 = 4
	AttrNASPort              uint8 = 5
	AttrServiceType          uint8 = 6
	AttrFramedProtocol       uint8 = 7
	AttrFramedIPAddress      uint8 = 8
	AttrFramedIPNetmask      uint8 = 9
	AttrFilterID             uint8 = 11
	AttrReplyMessage         uint8 = 18
	AttrVendorSpecific       uint8 = 26
	AttrSessionTimeout       uint8 = 27
	AttrIdleTimeout          uint8 = 28
	AttrCalledStationID      uint8 = 30
	AttrCallingStationID     uint8 = 31
	AttrNASIdentifier        uint8 = 32
	AttrAcctStatusType       uint8 = 40
	AttrAcctDelayTime        uint8 = 41
	AttrAcctInputOctets      uint8 = 42
	AttrAcctOutputOctets     uint8 = 43
	AttrAcctSessionID        uint8 = 44
	AttrAcctAuthentic        uint8 = 45
	AttrAcctSessionTime      uint8 = 46
	AttrAcctInputPackets     uint8 = 47
	AttrAcctOutputPackets    uint8 = 48
	AttrAcctTerminateCause   uint8 = 49
	AttrAcctInputGigawords   uint8 = 52
	AttrAcctOutputGigawords  uint8 = 53
	AttrEventTimestamp       uint8 = 55
	AttrCHAPChallenge        uint8 = 60
	AttrNASPortType          uint8 = 61
	AttrMessageAuthenticator uint8 = 80
	AttrAcctInterimInterval  uint8 = 85
	AttrNASPortID            uint8 = 87
	AttrFramedPool           uint8 = 88
	AttrErrorCause           uint8 = 101
)

// Acct-Status-Type values (RFC 2866).
const (
	AcctStatusStart         uint32 = 1
	AcctStatusStop          uint32 = 2
	AcctStatusInterimUpdate uint32 = 3
	AcctStatusAccountingOn  uint32 = 7
	AcctStatusAccountingOff uint32 = 8
)

// Well-known IANA Private Enterprise Numbers (Vendor IDs).
const (
	VendorCisco      uint32 = 9
	VendorMicrosoft  uint32 = 311
	VendorHuawei     uint32 = 2011
	VendorJuniper    uint32 = 2636
	VendorUnisphere  uint32 = 4874
	VendorRoaringPen uint32 = 10055
	VendorWISPr      uint32 = 14122
	VendorChilliSpot uint32 = 14559
	VendorMikroTik   uint32 = 14988
)

// VSADef describes a Vendor-Specific Attribute definition.
type VSADef struct {
	VendorName  string `json:"vendor_name"`
	VendorID    uint32 `json:"vendor_id"`
	AttrName    string `json:"attr_name"`
	AttrID      uint8  `json:"attr_id"`
	DataType    string `json:"data_type"` // string, integer, ipaddr, octets
	Description string `json:"description"`
}

// Registry stores standard and dynamic VSA definitions for universal RAS support.
type Registry struct {
	mu       sync.RWMutex
	byName   map[string]VSADef
	byID     map[uint64]VSADef
	stdNames map[string]uint8
}

func makeKey(vendorID uint32, attrID uint8) uint64 {
	return (uint64(vendorID) << 8) | uint64(attrID)
}

// NewRegistry creates a dictionary pre-populated with RFC and major RAS vendor VSAs.
func NewRegistry() *Registry {
	r := &Registry{
		byName: make(map[string]VSADef),
		byID:   make(map[uint64]VSADef),
		stdNames: map[string]uint8{
			"user-name":             AttrUserName,
			"service-type":          AttrServiceType,
			"framed-protocol":       AttrFramedProtocol,
			"framed-ip-address":     AttrFramedIPAddress,
			"framed-ip-netmask":     AttrFramedIPNetmask,
			"filter-id":             AttrFilterID,
			"reply-message":         AttrReplyMessage,
			"session-timeout":       AttrSessionTimeout,
			"idle-timeout":          AttrIdleTimeout,
			"acct-interim-interval": AttrAcctInterimInterval,
			"framed-pool":           AttrFramedPool,
		},
	}

	builtins := []VSADef{
		// Microsoft (311) — essential for PPTP, L2TP/IPsec, SSTP
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-CHAP-Response", AttrID: 1, DataType: "octets"},
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-CHAP-Error", AttrID: 2, DataType: "string"},
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-MPPE-Encryption-Policy", AttrID: 7, DataType: "integer"},
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-MPPE-Encryption-Types", AttrID: 8, DataType: "integer"},
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-CHAP-Challenge", AttrID: 11, DataType: "octets"},
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-MPPE-Send-Key", AttrID: 16, DataType: "octets"},
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-MPPE-Recv-Key", AttrID: 17, DataType: "octets"},
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-CHAP2-Response", AttrID: 25, DataType: "octets"},
		{VendorName: "Microsoft", VendorID: VendorMicrosoft, AttrName: "MS-CHAP2-Success", AttrID: 26, DataType: "octets"},

		// MikroTik (14988)
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Recv-Limit", AttrID: 1, DataType: "integer"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Xmit-Limit", AttrID: 2, DataType: "integer"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Group", AttrID: 3, DataType: "string"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Rate-Limit", AttrID: 8, DataType: "string"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Realm", AttrID: 9, DataType: "string"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Host-IP", AttrID: 10, DataType: "ipaddr"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Mark-Id", AttrID: 11, DataType: "string"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Recv-Limit-Gigawords", AttrID: 14, DataType: "integer"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Xmit-Limit-Gigawords", AttrID: 15, DataType: "integer"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Total-Limit", AttrID: 17, DataType: "integer"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Total-Limit-Gigawords", AttrID: 18, DataType: "integer"},
		{VendorName: "MikroTik", VendorID: VendorMikroTik, AttrName: "Mikrotik-Address-List", AttrID: 19, DataType: "string"},

		// Cisco (9)
		{VendorName: "Cisco", VendorID: VendorCisco, AttrName: "Cisco-AVPair", AttrID: 1, DataType: "string"},

		// Huawei (2011)
		{VendorName: "Huawei", VendorID: VendorHuawei, AttrName: "Huawei-Input-Average-Rate", AttrID: 2, DataType: "integer"},
		{VendorName: "Huawei", VendorID: VendorHuawei, AttrName: "Huawei-Input-Peak-Rate", AttrID: 3, DataType: "integer"},
		{VendorName: "Huawei", VendorID: VendorHuawei, AttrName: "Huawei-Output-Average-Rate", AttrID: 5, DataType: "integer"},
		{VendorName: "Huawei", VendorID: VendorHuawei, AttrName: "Huawei-Output-Peak-Rate", AttrID: 6, DataType: "integer"},

		// Juniper / ERX (2636 / 4874)
		{VendorName: "Juniper", VendorID: VendorJuniper, AttrName: "Juniper-Local-User-Name", AttrID: 1, DataType: "string"},
		{VendorName: "Unisphere", VendorID: VendorUnisphere, AttrName: "ERX-Ingress-Policy-Name", AttrID: 10, DataType: "string"},
		{VendorName: "Unisphere", VendorID: VendorUnisphere, AttrName: "ERX-Egress-Policy-Name", AttrID: 11, DataType: "string"},

		// WISPr (14122) — universal hotspot / CoovaChilli / pfSense / captive portals
		{VendorName: "WISPr", VendorID: VendorWISPr, AttrName: "WISPr-Bandwidth-Max-Up", AttrID: 7, DataType: "integer"},
		{VendorName: "WISPr", VendorID: VendorWISPr, AttrName: "WISPr-Bandwidth-Max-Down", AttrID: 8, DataType: "integer"},

		// ChilliSpot (14559)
		{VendorName: "ChilliSpot", VendorID: VendorChilliSpot, AttrName: "ChilliSpot-Max-Input-Octets", AttrID: 1, DataType: "integer"},
		{VendorName: "ChilliSpot", VendorID: VendorChilliSpot, AttrName: "ChilliSpot-Max-Output-Octets", AttrID: 2, DataType: "integer"},
		{VendorName: "ChilliSpot", VendorID: VendorChilliSpot, AttrName: "ChilliSpot-Max-Total-Octets", AttrID: 3, DataType: "integer"},
		{VendorName: "ChilliSpot", VendorID: VendorChilliSpot, AttrName: "ChilliSpot-Bandwidth-Max-Up", AttrID: 4, DataType: "integer"},
		{VendorName: "ChilliSpot", VendorID: VendorChilliSpot, AttrName: "ChilliSpot-Bandwidth-Max-Down", AttrID: 5, DataType: "integer"},

		// Roaring Penguin / accel-ppp (10055)
		{VendorName: "Roaring-Penguin", VendorID: VendorRoaringPen, AttrName: "RP-Upstream-Speed-Limit", AttrID: 1, DataType: "integer"},
		{VendorName: "Roaring-Penguin", VendorID: VendorRoaringPen, AttrName: "RP-Downstream-Speed-Limit", AttrID: 2, DataType: "integer"},
	}

	for _, d := range builtins {
		r.RegisterVSA(d)
	}
	return r
}

// RegisterVSA adds or updates a VSA entry at runtime.
func (r *Registry) RegisterVSA(def VSADef) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.byName[strings.ToLower(def.AttrName)] = def
	r.byID[makeKey(def.VendorID, def.AttrID)] = def
}

// LookupVSA finds a VSA by name (case-insensitive).
func (r *Registry) LookupVSA(name string) (VSADef, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	def, ok := r.byName[strings.ToLower(strings.TrimSpace(name))]
	return def, ok
}

// LookupStandard finds a standard RFC attribute type by name.
func (r *Registry) LookupStandard(name string) (uint8, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	id, ok := r.stdNames[strings.ToLower(strings.TrimSpace(name))]
	return id, ok
}

// ListAll returns all registered VSA definitions.
func (r *Registry) ListAll() []VSADef {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]VSADef, 0, len(r.byName))
	for _, d := range r.byName {
		out = append(out, d)
	}
	return out
}

// EncodeValue encodes a string value into RADIUS wire bytes according to DataType.
func EncodeValue(dataType, value string) ([]byte, error) {
	switch strings.ToLower(dataType) {
	case "string", "":
		return []byte(value), nil
	case "integer":
		v, err := strconv.ParseUint(strings.TrimSpace(value), 10, 32)
		if err != nil {
			return nil, fmt.Errorf("invalid integer value %q: %w", value, err)
		}
		buf := make([]byte, 4)
		binary.BigEndian.PutUint32(buf, uint32(v))
		return buf, nil
	case "ipaddr":
		ip := net.ParseIP(strings.TrimSpace(value)).To4()
		if ip == nil {
			return nil, fmt.Errorf("invalid IPv4 address %q", value)
		}
		return ip, nil
	default:
		return []byte(value), nil
	}
}

// TerminateCauseName maps RFC 2866 Acct-Terminate-Cause integer to human-readable string.
func TerminateCauseName(code uint32) string {
	switch code {
	case 1:
		return "User-Request"
	case 2:
		return "Lost-Carrier"
	case 3:
		return "Lost-Service"
	case 4:
		return "Idle-Timeout"
	case 5:
		return "Session-Timeout"
	case 6:
		return "Admin-Reset"
	case 7:
		return "Admin-Reboot"
	case 8:
		return "Port-Error"
	case 9:
		return "NAS-Error"
	case 10:
		return "NAS-Request"
	case 11:
		return "NAS-Reboot"
	case 15:
		return "Service-Unavailable"
	default:
		if code == 0 {
			return "Unknown"
		}
		return fmt.Sprintf("Cause-%d", code)
	}
}
