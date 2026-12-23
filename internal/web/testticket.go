package web

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"

	"github.com/yoandryrf/escpos-printer-simulator/internal/render"
)

// printTestTicket handles POST /api/printers/{name}/test-ticket.
func (s *Server) printTestTicket(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.printer(w, r); ok {
		writePrinted(w, p.Name(), sendTicket(p.Addr(), testTicket(p.Name(), p.Width())))
	}
}

// testTicket returns a sample ESC/POS receipt for the named printer, laid out for its paper width in mm.
func testTicket(printer string, widthMM int) []byte {
	const (
		center, left   = "\x1ba\x01", "\x1ba\x00"
		bold, regular  = "\x1bE\x01", "\x1bE\x00"
		big, normal    = "\x1d!\x11", "\x1d!\x00"
		reverse, plain = "\x1dB\x01", "\x1dB\x00"
	)
	dots := render.Dots(widthMM)
	rule := strings.Repeat("-", dots/12) + "\n"
	var b bytes.Buffer
	// row prints name on the left and price right-aligned with ESC $; both must be ASCII.
	row := func(name, price string) {
		x := dots - len(price)*12
		b.WriteString(name + "\x1b$")
		b.Write([]byte{byte(x), byte(x >> 8)})
		b.WriteString(price + "\n")
	}
	b.WriteString("\x1b@\x1bt\x10" + center + big + "TEST TICKET\n" + normal)
	fmt.Fprintf(&b, "%s\n%d mm paper\n\n%s%s", printer, widthMM, left, rule)
	row("2 x Flat white", "7.00")
	row("1 x Avocado toast", "8.50")
	row("1 x Orange juice", "4.20")
	row("2 x Almond croissant", "6.40")
	b.WriteString(rule + bold)
	row("TOTAL", "26.10")
	b.WriteString(regular + "\n" + center + reverse + " IT WORKS " + plain + "\n")
	b.WriteString("\xe1 \xe9 \xed \xf3 \xfa \xf1 \xfc \xe7 \x80\n\n") // á é í ó ú ñ ü ç € in WPC1252
	b.WriteString("\x1dh\x40\x1dw\x02\x1dH\x02\x1dk\x49\x0b{BTEST-1234\n")
	const link = "https://github.com/yoandryrf/escpos-printer-simulator"
	b.WriteString("\x1d(k\x03\x001C\x04\x1d(k\x03\x001E1\x1d(k" + string([]byte{byte(len(link) + 3), 0}) + "1P0" + link + "\x1d(k\x03\x001Q0")
	b.WriteString("\n" + left + "\x1dVA\x03")
	return b.Bytes()
}
