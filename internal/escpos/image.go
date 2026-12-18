package escpos

import (
	"fmt"
	"hash/crc32"
)

const maxImageBytes = 4 << 20

// le16 reads a little-endian 16-bit value.
func le16(lo, hi byte) int { return int(lo) | int(hi)<<8 }

// rowImage builds an Image from row-major bits (GS v 0, GS ( L).
func rowImage(src string, data []byte, width, height int) *Image {
	img := &Image{Source: src, Width: width, Height: height, ScaleX: 1, ScaleY: 1, Bits: append([]byte(nil), data...)}
	img.Sum = sum(img.Bits)
	return img
}

// columnImage builds an Image from column-major data where each column has rowBytes bytes,
// MSB at the top (ESC *, GS *).
func columnImage(src string, data []byte, width, rowBytes int) *Image {
	height := rowBytes * 8
	stride := (width + 7) / 8
	bits := make([]byte, stride*height)
	for x := 0; x < width; x++ {
		for rb := 0; rb < rowBytes; rb++ {
			v := data[x*rowBytes+rb]
			for bit := 0; bit < 8; bit++ {
				if v&(0x80>>bit) != 0 {
					y := rb*8 + bit
					bits[y*stride+x/8] |= 0x80 >> (x % 8)
				}
			}
		}
	}
	return &Image{Source: src, Width: width, Height: height, ScaleX: 1, ScaleY: 1, Bits: bits, Sum: sum(bits)}
}

// sum is a short checksum of image bits, used in goldens instead of the bits themselves.
func sum(b []byte) string { return fmt.Sprintf("%08x", crc32.ChecksumIEEE(b)) }
