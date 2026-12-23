package escpos

import "fmt"

// dle decodes real-time DLE commands.
func (d *Decoder) dle(b []byte) (int, *Op) {
	if len(b) < 2 {
		return 0, nil
	}
	switch b[1] {
	case 0x04:
		if len(b) < 3 {
			return 0, nil
		}
		n := int(b[2])
		if n == 7 || n == 8 || n == 18 {
			if len(b) < 4 {
				return 0, nil
			}
			return 4, &Op{Kind: KindStatusQuery, Name: fmt.Sprintf("DLE EOT %d %d", n, b[3]), Query: &Query{Kind: "dle_eot", N: n}}
		}
		return 3, &Op{Kind: KindStatusQuery, Name: fmt.Sprintf("DLE EOT %d", n), Query: &Query{Kind: "dle_eot", N: n}}
	case 0x05:
		if len(b) < 3 {
			return 0, nil
		}
		return 3, &Op{Kind: KindRealtime, Name: fmt.Sprintf("DLE ENQ %d", b[2]), N: int(b[2])}
	case 0x14:
		if len(b) < 3 {
			return 0, nil
		}
		switch b[2] {
		case 1:
			if len(b) < 5 {
				return 0, nil
			}
			pin := 2
			if b[3] == 1 {
				pin = 5
			}
			return 5, &Op{Kind: KindDrawerKick, Name: fmt.Sprintf("DLE DC4 1 drawer pulse pin %d", pin),
				Kick: &Kick{Pin: pin, OnMs: int(b[4]) * 100, OffMs: int(b[4]) * 100}}
		case 8:
			if len(b) < 7 {
				return 0, nil
			}
			return 7, warn("DLE DC4 8", "clear buffer ignored")
		default:
			if len(b) < 5 {
				return 0, nil
			}
			return 5, warn(fmt.Sprintf("DLE DC4 %d", b[2]), "not supported")
		}
	default:
		return 1, warn("DLE", fmt.Sprintf("unknown real-time command 0x%02X", b[1]))
	}
}

// fs decodes FS commands: FS q and FS p store and print logos; kanji commands are skipped by length.
func (d *Decoder) fs(b []byte) (int, *Op) {
	if len(b) < 2 {
		return 0, nil
	}
	name := "FS " + cmdName(b[1])
	switch b[1] {
	case '&', '.':
		return 2, warn(name, "kanji mode ignored")
	case '!', '-', 'C', 'W', 'r':
		if len(b) < 3 {
			return 0, nil
		}
		return 3, warn(name, "kanji setting ignored")
	case 'p':
		if len(b) < 4 {
			return 0, nil
		}
		m := int(b[3]) % 48
		return 4, d.printLogo(fmt.Sprintf("FS p %d", b[2]), fmt.Sprintf("#%d", b[2]), fmt.Sprintf("logo %d", b[2]), 1+m&1, 1+m>>1&1)
	case 'S':
		if len(b) < 4 {
			return 0, nil
		}
		return 4, warn(name, "not supported")
	case 'q':
		if len(b) < 3 {
			return 0, nil
		}
		i := 3
		for k := 0; k < int(b[2]); k++ {
			if len(b) < i+4 {
				return 0, nil
			}
			i += 4 + le16(b[i], b[i+1])*le16(b[i+2], b[i+3])*8
			if i > maxImageBytes {
				return 3, warn(name, "NV image too large")
			}
		}
		if len(b) < i {
			return 0, nil
		}
		return i, d.fsLogos(b[:i], int(b[2]))
	case '(':
		if len(b) < 5 {
			return 0, nil
		}
		total := 5 + le16(b[3], b[4])
		if len(b) < total {
			return 0, nil
		}
		return total, warn(fmt.Sprintf("FS ( %s", cmdName(b[2])), "not supported")
	default:
		return 2, warn(name, "unknown command")
	}
}
