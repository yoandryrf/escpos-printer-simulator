package escpos

import (
	"bytes"
	"strings"

	"golang.org/x/text/encoding/charmap"
)

// codePages maps ESC t numbers to character tables.
var codePages = map[int]*charmap.Charmap{
	0:  charmap.CodePage437,
	2:  charmap.CodePage850,
	16: charmap.Windows1252,
	17: charmap.CodePage866,
	18: charmap.CodePage852,
	19: charmap.CodePage858,
}

// intlPositions are the ASCII codes that ESC R replaces.
var intlPositions = []byte{0x23, 0x24, 0x40, 0x5B, 0x5C, 0x5D, 0x5E, 0x60, 0x7B, 0x7C, 0x7D, 0x7E}

// intlSets holds, per ESC R number, the 12 runes for intlPositions.
var intlSets = map[int]string{
	0:  "#$@[\\]^`{|}~",
	1:  "#$à°ç§^`éùè¨",
	2:  "#$§ÄÖÜ^`äöüß",
	3:  "£$@[\\]^`{|}~",
	4:  "#$@ÆØÅ^`æøå~",
	5:  "#¤ÉÄÖÅÜéäöåü",
	6:  "#$@°\\é^ùàòèì",
	7:  "₧$@¡Ñ¿^`¨ñ}~",
	8:  "#$@[¥]^`{|}~",
	9:  "#¤ÉÆØÅÜéæøåü",
	10: "#$ÉÆØÅÜéæøåü",
	11: "#$á¡Ñ¿é`íñóú",
	12: "#$á¡Ñ¿éüíñóú",
}

// decodeText converts printable bytes to a string using the code page and international set.
func decodeText(b []byte, page, charset int) string {
	cm := codePages[page]
	if cm == nil {
		cm = charmap.CodePage437
	}
	set := []rune(intlSets[charset])
	var sb strings.Builder
	for _, c := range b {
		if c < 0x80 && charset != 0 && len(set) == 12 {
			if k := bytes.IndexByte(intlPositions, c); k >= 0 {
				sb.WriteRune(set[k])
				continue
			}
		}
		sb.WriteRune(cm.DecodeByte(c))
	}
	return sb.String()
}
