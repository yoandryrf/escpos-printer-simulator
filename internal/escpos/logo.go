package escpos

import (
	"encoding/json"
	"fmt"
	"maps"
	"strings"
)

// maxLogoBytes is the logo memory of a printer. Real printers have 256 to 384 KB.
const maxLogoBytes = 1 << 20

// maxLogos is how many logos fit, whatever their size.
const maxLogos = 512

// Logos are the images kept in the printer's non-volatile memory, by key: "#n" for FS q logo n and
// "G:xy" for the GS ( L logo with key characters xy.
type Logos map[string]*Image

type logoJSON struct {
	Width  int    `json:"width"`
	Height int    `json:"height"`
	Bits   []byte `json:"bits"`
}

// MarshalJSON includes the image bits, which the JSON of an Image leaves out.
func (l Logos) MarshalJSON() ([]byte, error) {
	out := make(map[string]logoJSON, len(l))
	for k, im := range l {
		out[k] = logoJSON{im.Width, im.Height, im.Bits}
	}
	return json.Marshal(out)
}

// UnmarshalJSON reads what MarshalJSON wrote and rejects images whose size does not match their bits.
func (l *Logos) UnmarshalJSON(data []byte) error {
	var in map[string]logoJSON
	if err := json.Unmarshal(data, &in); err != nil {
		return err
	}
	*l = Logos{}
	for k, im := range in {
		if im.Width <= 0 || im.Height <= 0 || len(im.Bits) != (im.Width+7)/8*im.Height {
			return fmt.Errorf("logo %q: %d bytes do not make a %dx%d image", k, len(im.Bits), im.Width, im.Height)
		}
		(*l)[k] = rowImage("logo", im.Bits, im.Width, im.Height)
	}
	return nil
}

// NewDecoderWith returns a decoder for a printer that already holds logos. The map is not modified.
func NewDecoderWith(logos Logos) *Decoder {
	d := NewDecoder()
	maps.Copy(d.logos, logos)
	for _, im := range logos {
		d.logoBytes += len(im.Bits)
	}
	return d
}

// DecodeWith decodes a complete job for a printer that already holds logos.
func DecodeWith(data []byte, logos Logos) []Op {
	d := NewDecoderWith(logos)
	return append(d.Feed(data), d.Close()...)
}

// Logos returns the logos now in memory, and whether the decoded data stored or deleted any.
func (d *Decoder) Logos() (Logos, bool) { return maps.Clone(d.logos), d.ownLogos != nil }

// UsedLogos returns the logos the job printed that were in memory before it. Decoding the same job with
// them gives the same ops, whatever the printer stores later.
func (d *Decoder) UsedLogos() Logos { return d.usedLogos }

// storeLogos adds logos after deleting the keys in drop. It reports false, changing nothing, if they do
// not fit in memory. Its cost does not depend on how many logos are stored, because a job can hold
// thousands of these commands.
func (d *Decoder) storeLogos(logos Logos, drop ...string) bool {
	size, count := d.logoBytes, len(d.logos)
	remove := func(k string) {
		if im := d.logos[k]; im != nil {
			size -= len(im.Bits)
			count--
		}
	}
	for _, k := range drop {
		if logos[k] == nil {
			remove(k)
		}
	}
	for k, im := range logos {
		remove(k)
		size += len(im.Bits)
		count++
	}
	if len(logos) > 0 && (size > maxLogoBytes || count > maxLogos) {
		return false
	}
	for _, k := range drop {
		delete(d.logos, k)
	}
	maps.Copy(d.logos, logos)
	d.logoBytes = size
	if d.ownLogos == nil {
		d.ownLogos = map[string]bool{}
	}
	for k := range logos {
		d.ownLogos[k] = true
	}
	return true
}

// logoKeys returns the keys of the stored logos that start with prefix.
func (d *Decoder) logoKeys(prefix string) []string {
	var keys []string
	for k := range d.logos {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	return keys
}

// printLogo returns the image op of the logo with key, or a missing logo op shown as label.
func (d *Decoder) printLogo(name, key, label string, sx, sy int) *Op {
	stored := d.logos[key]
	if stored == nil {
		return &Op{Kind: KindMissingLogo, Name: name + " print logo", Text: label, Style: d.style(),
			Warning: name + ": this printer has no " + label + " stored"}
	}
	if !d.ownLogos[key] {
		if d.usedLogos == nil {
			d.usedLogos = Logos{}
		}
		d.usedLogos[key] = stored
	}
	img := *stored
	img.Source, img.ScaleX, img.ScaleY = "logo", sx, sy
	return &Op{Kind: KindImage, Name: fmt.Sprintf("%s print logo %dx%d", name, img.Width, img.Height), Image: &img, Style: d.style()}
}

// fsLogos stores the n images of FS q, already complete in b, in place of every earlier FS q logo.
func (d *Decoder) fsLogos(b []byte, n int) *Op {
	logos := Logos{}
	i := 3
	for k := 1; k <= n; k++ {
		x, y := le16(b[i], b[i+1]), le16(b[i+2], b[i+3])
		i += 4
		if x > 0 && y > 0 {
			logos[fmt.Sprintf("#%d", k)] = columnImage("logo", b[i:i+x*y*8], x*8, y)
		}
		i += x * y * 8
	}
	if !d.storeLogos(logos, d.logoKeys("#")...) {
		return warn("FS q", "not enough memory for the logos")
	}
	return &Op{Kind: KindDefineImage, Name: fmt.Sprintf("FS q store %d logos", len(logos))}
}

// gsLogo handles the logo functions of GS ( L: 65 delete all, 66 delete one, 67 store and 69 print.
func (d *Decoder) gsLogo(p []byte) *Op {
	name := fmt.Sprintf("GS ( L fn=%d", p[1])
	at := map[byte]int{66: 2, 67: 3, 69: 2}[p[1]] // where the two key characters are
	need := map[byte]int{65: 5, 66: 4, 67: 11, 69: 6}[p[1]]
	if len(p) < need {
		return warn(name, "too short")
	}
	if p[1] == 65 {
		if string(p[2:5]) != "CLR" {
			return warn(name, "missing CLR")
		}
		d.storeLogos(nil, d.logoKeys("G:")...)
		return &Op{Kind: KindConfig, Name: name + " delete all logos"}
	}
	if p[at] < 32 || p[at] > 126 || p[at+1] < 32 || p[at+1] > 126 {
		return warn(name, "logo key must be two printable characters")
	}
	key := "G:" + string(p[at:at+2])
	label := "logo " + string(p[at:at+2])
	switch p[1] {
	case 66:
		d.storeLogos(nil, key)
		return &Op{Kind: KindConfig, Name: name + " delete " + label}
	case 69:
		return d.printLogo(name, key, label, min(max(1, int(p[4])), 2), min(max(1, int(p[5])), 2))
	}
	w, h := le16(p[6], p[7]), le16(p[8], p[9])
	size := (w + 7) / 8 * h
	if size == 0 || len(p)-11 < size {
		return warn(name, "logo data shorter than declared")
	}
	if !d.storeLogos(Logos{key: rowImage("logo", p[11:11+size], w, h)}) {
		return warn(name, "not enough memory for the logo")
	}
	return &Op{Kind: KindDefineImage, Name: fmt.Sprintf("%s store %s %dx%d", name, label, w, h)}
}
