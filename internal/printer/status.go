package printer

import "github.com/yoandryrf/network-printer-simulator/internal/config"

// fixedBits are bits 1 and 4, always set in DLE EOT replies.
const fixedBits = 0x12

// eotStatus builds the DLE EOT n reply (n = 1 printer, 2 offline cause, 3 error, 4 paper sensor).
func eotStatus(s State, n int) ([]byte, bool) {
	b := byte(fixedBits)
	switch n {
	case 1:
		if s.DrawerOpen {
			b |= 0x04
		}
		if s.Offline() {
			b |= 0x08
		}
	case 2:
		if s.CoverOpen {
			b |= 0x04
		}
		if s.PaperOut {
			b |= 0x20
		}
		if s.Error != "none" {
			b |= 0x40
		}
	case 3:
		if s.Error == "recoverable" {
			b |= 0x08
		}
		if s.Error == "unrecoverable" {
			b |= 0x20
		}
	case 4:
		if s.PaperNearEnd {
			b |= 0x0C
		}
		if s.PaperOut {
			b |= 0x60
		}
	default:
		return nil, false
	}
	return []byte{b}, true
}

// gsrStatus builds the GS r n reply (1/49 paper sensor, 2/50 drawer).
func gsrStatus(s State, n int) ([]byte, bool) {
	var b byte
	switch n {
	case 1, 49:
		if s.PaperNearEnd {
			b |= 0x03
		}
		if s.PaperOut {
			b |= 0x0C
		}
	case 2, 50:
		if s.DrawerOpen {
			b |= 0x01
		}
	default:
		return nil, false
	}
	return []byte{b}, true
}

// asbStatus builds the 4-byte Automatic Status Back message.
func asbStatus(s State) []byte {
	b := []byte{0x10, 0, 0, 0}
	if s.DrawerOpen {
		b[0] |= 0x04
	}
	if s.Offline() {
		b[0] |= 0x08
	}
	if s.CoverOpen {
		b[0] |= 0x20
	}
	if s.Error == "recoverable" {
		b[1] |= 0x08
	}
	if s.Error == "unrecoverable" {
		b[1] |= 0x20
	}
	if s.PaperNearEnd {
		b[2] |= 0x03
	}
	if s.PaperOut {
		b[2] |= 0x0C
	}
	return b
}

// asbChanged reports whether a change from a to b is covered by the GS a mask
// (bit 0 drawer, bit 1 online/offline, bit 2 error, bit 3 paper sensor).
func asbChanged(a, b State, mask int) bool {
	return mask&1 != 0 && a.DrawerOpen != b.DrawerOpen ||
		mask&2 != 0 && (a.Offline() != b.Offline() || a.CoverOpen != b.CoverOpen) ||
		mask&4 != 0 && a.Error != b.Error ||
		mask&8 != 0 && (a.PaperNearEnd != b.PaperNearEnd || a.PaperOut != b.PaperOut)
}

// identity builds the GS I n reply: 1-byte IDs for n = 1..3 (49..51), "_" + text + NUL for 65..69
// (69, additional fonts, is empty: none mounted).
func identity(id config.Identity, n int) ([]byte, bool) {
	text := func(s string) []byte { return append(append([]byte{0x5F}, s...), 0) }
	switch n {
	case 1, 49:
		return []byte{0x20}, true
	case 2, 50:
		return []byte{0x02}, true
	case 3, 51:
		return []byte{0x40}, true
	case 65:
		return text(id.Firmware), true
	case 66:
		return text(id.Maker), true
	case 67:
		return text(id.Model), true
	case 68:
		return text(id.Serial), true
	case 69:
		return text(""), true
	}
	return nil, false
}
