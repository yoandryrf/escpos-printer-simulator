// Package pdf417 encodes PDF417 symbols (ISO/IEC 15438) with the shape and error correction options
// that receipt printers offer.
package pdf417

import (
	"errors"
	"math/big"
	"strings"
)

const (
	minRows, maxRows = 3, 90
	maxColumns       = 30
	maxWords         = 928
	maxData          = 2710 // digits, the densest content, that fit in a symbol

	startPattern = 0x1fea8 // 17 modules
	stopPattern  = 0x3fa29 // 18 modules
	padWord      = 900
)

// Options choose the shape and error correction of a symbol.
type Options struct {
	Columns    int // data columns; 0 chooses the widest symbol that MaxColumns allows
	Rows       int // 0 for as many as needed
	MaxColumns int // columns that fit on the paper
	Level      int // error correction level, 0 to 8, used if Ratio is 0
	Ratio      int // error correction words per 10 data words; it chooses the level
}

// Width returns the width in modules of a symbol with that many data columns.
func Width(columns int) int { return 17*(columns+4) + 1 }

// Encode returns the rows of the symbol for data; each row has one bool per module, true for black.
func Encode(data string, o Options) ([][]bool, error) {
	if len(data) > maxData {
		return nil, errors.New("too much data for one symbol")
	}
	words := compact(data)
	level := o.Level
	if o.Ratio > 0 {
		level = ratioLevel(len(words) * o.Ratio / 10)
	}
	ec := 2 << level
	columns, rows, err := shape(1+len(words)+ec, o)
	if err != nil {
		return nil, err
	}
	n := columns*rows - ec
	words = append([]int{n}, words...)
	for len(words) < n {
		words = append(words, padWord)
	}
	words = append(words, errorCorrection(words, ec)...)

	symbol := make([][]bool, rows)
	for r := range symbol {
		// Every row says its number and, in turns of three, the row count, the level and the column count.
		info := [3]int{(rows - 1) / 3, level*3 + (rows-1)%3, columns - 1}
		table, base := codewords[r%3], r/3*30
		row := appendModules(make([]bool, 0, Width(columns)), startPattern, 17)
		row = appendModules(row, table[base+info[r%3]], 17)
		for _, w := range words[r*columns : (r+1)*columns] {
			row = appendModules(row, table[w], 17)
		}
		row = appendModules(row, table[base+info[(r+2)%3]], 17)
		symbol[r] = appendModules(row, stopPattern, 18)
	}
	return symbol, nil
}

// ratioLevel returns the level a printer uses to get about want error correction words.
func ratioLevel(want int) int {
	for i, most := range []int{3, 10, 20, 45, 100, 200, 400} {
		if want <= most {
			return i + 1
		}
	}
	return 8
}

// shape returns the columns and rows of a symbol that holds total words.
func shape(total int, o Options) (columns, rows int, err error) {
	rowsFor := func(columns int) int {
		if o.Rows > 0 {
			return o.Rows
		}
		return max(minRows, (total+columns-1)/columns)
	}
	fits := func(columns int) bool {
		n := columns * rowsFor(columns)
		return n >= total && n <= maxWords && rowsFor(columns) <= maxRows
	}
	widest := min(o.MaxColumns, maxColumns)
	switch {
	case o.Columns > widest || widest < 1:
		return 0, 0, errors.New("wider than the print area")
	case o.Columns > 0:
		columns = o.Columns
	case o.Rows > 0:
		columns = min(widest, (total+o.Rows-1)/o.Rows)
	default:
		for columns = min(widest, total/minRows); columns > 1 && !fits(columns); columns-- {
		}
	}
	if !fits(columns) {
		return 0, 0, errors.New("the data does not fit in its rows and columns")
	}
	return columns, rowsFor(columns), nil
}

// appendModules appends the lowest n bits of pattern to row, highest first.
func appendModules(row []bool, pattern, n int) []bool {
	for i := n - 1; i >= 0; i-- {
		row = append(row, pattern>>i&1 == 1)
	}
	return row
}

// errorCorrection returns the n Reed-Solomon words of words, over the integers modulo 929.
func errorCorrection(words []int, n int) []int {
	const mod = 929
	// gen is the product of (x - 3^i) for i from 1 to n, without its leading 1, highest power first.
	gen := make([]int, n)
	root := 1
	for i := 0; i < n; i++ {
		root = root * 3 % mod
		prev := 1
		for j := 0; j <= i; j++ {
			prev, gen[j] = gen[j], (gen[j]+(mod-root)*prev)%mod
		}
	}
	rem := make([]int, n)
	for _, w := range words {
		k := (w + rem[0]) % mod
		for j := range rem {
			next := 0
			if j+1 < n {
				next = rem[j+1]
			}
			rem[j] = (next + (mod-k)*gen[j]) % mod
		}
	}
	for j := range rem {
		rem[j] = (mod - rem[j]) % mod
	}
	return rem
}

const (
	minDigits = 13 // shorter runs of digits take less space as text
	minText   = 5  // shorter runs of text take less space as bytes
)

// compact turns data into codewords, using the densest mode for each part.
func compact(data string) []int {
	var words []int
	for i := 0; i < len(data); {
		rest := data[i:]
		n := digitRun(rest)
		if n >= minDigits {
			words = compactDigits(append(words, 902), rest[:n])
		} else if n = textRun(rest); n >= minText || n == len(rest) {
			if i > 0 { // a symbol starts in text mode
				words = append(words, 900)
			}
			words = compactText(words, rest[:n])
		} else {
			for n = 1; n < len(rest) && digitRun(rest[n:]) < minDigits && textRun(rest[n:]) < minText; n++ {
			}
			words = compactBytes(words, rest[:n])
		}
		i += n
	}
	return words
}

// digitRun returns how many digits s starts with.
func digitRun(s string) int {
	return len(s) - len(strings.TrimLeft(s, "0123456789"))
}

// textRun returns how many characters of s, from its start, are better in text mode.
func textRun(s string) int {
	i := 0
	for i < len(s) {
		if n := digitRun(s[i:]); n >= minDigits {
			return i
		} else if n > 0 {
			i += n
		} else if c := s[i]; c >= ' ' && c <= '~' || c == '\t' || c == '\r' || c == '\n' {
			i++
		} else {
			return i
		}
	}
	return i
}

// compactDigits appends s in numeric mode: each 44 digits, after a 1, as a number in base 900.
func compactDigits(words []int, s string) []int {
	base, digit := big.NewInt(900), new(big.Int)
	for len(s) > 0 {
		n := min(44, len(s))
		v, _ := new(big.Int).SetString("1"+s[:n], 10)
		group := make([]int, n/3+1)
		for i := len(group) - 1; i >= 0; i-- {
			v.DivMod(v, base, digit)
			group[i] = int(digit.Int64())
		}
		words, s = append(words, group...), s[n:]
	}
	return words
}

// compactBytes appends s in byte mode: each 6 bytes as 5 words, and the rest one by one.
func compactBytes(words []int, s string) []int {
	mode := 901
	if len(s)%6 == 0 {
		mode = 924
	}
	words = append(words, mode)
	for ; len(s) >= 6; s = s[6:] {
		v := 0
		for i := 0; i < 6; i++ {
			v = v<<8 | int(s[i])
		}
		var group [5]int
		for i := 4; i >= 0; i-- {
			group[i], v = v%900, v/900
		}
		words = append(words, group[:]...)
	}
	for i := 0; i < len(s); i++ {
		words = append(words, int(s[i]))
	}
	return words
}

// The characters of each text submode, by value. Punctuation is only used for one character at a time.
const (
	upper = iota
	lower
	mixed
	punct
)

var submodes = [4]string{
	upper: "ABCDEFGHIJKLMNOPQRSTUVWXYZ ",
	lower: "abcdefghijklmnopqrstuvwxyz ",
	mixed: "0123456789&\r\t,:#-.$/+%*=^\x00 ",
	punct: ";<>@[\\]_`~!\r\t,:\n-.$/\"|*()?{}'",
}

// compactText appends s, all printable ASCII, tabs or line breaks, in text mode: two values per word.
func compactText(words []int, s string) []int {
	// latch[from][to] is the value that changes the submode.
	latch := [3][3]int{upper: {lower: 27, mixed: 28}, lower: {mixed: 28}, mixed: {upper: 28, lower: 27}}
	var values []int
	mode := upper
next:
	for i := 0; i < len(s); i++ {
		if v := strings.IndexByte(submodes[mode], s[i]); v >= 0 {
			values = append(values, v)
			continue
		}
		for to := upper; to <= mixed; to++ {
			v := strings.IndexByte(submodes[to], s[i])
			if v < 0 {
				continue
			}
			if mode == lower && to == upper {
				values = append(values, 27, v) // for this character only
			} else {
				values = append(values, latch[mode][to], v)
				mode = to
			}
			continue next
		}
		values = append(values, 29, strings.IndexByte(submodes[punct], s[i]))
	}
	if len(values)%2 == 1 {
		values = append(values, 29)
	}
	for i := 0; i < len(values); i += 2 {
		words = append(words, values[i]*30+values[i+1])
	}
	return words
}
