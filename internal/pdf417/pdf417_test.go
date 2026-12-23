package pdf417

import (
	"slices"
	"strings"
	"testing"

	reference "github.com/boombuler/barcode/pdf417"
)

// TestEncodeMatchesReference compares whole symbols with another encoder. It only has symbols whose row
// count is a multiple of 3, because the other encoder writes a wrong row count in the rest.
func TestEncodeMatchesReference(t *testing.T) {
	checked := 0
	for _, data := range []string{
		"PDF417", "Order 1042, table 7", "https://example.com/r/1042", "a;b", "M1DOE/JANE EABC123 MADBCN",
		"12345678901234567890123456789012345678901234567890", "Total: 0000000012345678 EUR",
		"\x01\x02\x03\xff\xfe\x80", "\x01\x02\x03\xff\xfe\x80\x90 then text", strings.Repeat("Receipt line 1\n", 12),
	} {
		for level := 0; level <= 5; level++ {
			ref, err := reference.Encode(data, byte(level))
			if err != nil {
				continue
			}
			b := ref.Bounds()
			rows := b.Dy() / 2
			if rows%3 != 0 {
				continue
			}
			got, err := Encode(data, Options{Columns: b.Dx()/17 - 4, MaxColumns: 30, Level: level})
			if err != nil || len(got) != rows {
				t.Fatalf("%q level %d: %d rows, want %d, err %v", data, level, len(got), rows, err)
			}
			checked++
			for y, row := range got {
				for x, black := range row {
					if r, _, _, _ := ref.At(x, y*2).RGBA(); black != (r == 0) {
						t.Fatalf("%q level %d: module %d of row %d differs", data, level, x, y)
					}
				}
			}
		}
	}
	if checked < 10 {
		t.Fatalf("only %d symbols compared", checked)
	}
}

func TestShape(t *testing.T) {
	for name, c := range map[string]struct {
		words         int
		o             Options
		columns, rows int // 0 if it must fail
	}{
		"widest":            {40, Options{MaxColumns: 7}, 7, 6},
		"at least 3 rows":   {10, Options{MaxColumns: 30}, 3, 4},
		"columns":           {40, Options{Columns: 2, MaxColumns: 7}, 2, 20},
		"columns, 3 rows":   {6, Options{Columns: 7, MaxColumns: 7}, 7, 3},
		"rows":              {40, Options{Rows: 10, MaxColumns: 7}, 4, 10},
		"both":              {40, Options{Columns: 5, Rows: 9, MaxColumns: 7}, 5, 9},
		"both too small":    {40, Options{Columns: 5, Rows: 7, MaxColumns: 7}, 0, 0},
		"wider than paper":  {40, Options{Columns: 8, MaxColumns: 7}, 0, 0},
		"no room":           {40, Options{}, 0, 0},
		"too many rows":     {200, Options{Columns: 2, MaxColumns: 7}, 0, 0},
		"rows need columns": {200, Options{Rows: 3, MaxColumns: 7}, 0, 0},
		"full":              {928, Options{MaxColumns: 30}, 29, 32},
		"over full":         {929, Options{MaxColumns: 30}, 0, 0},
	} {
		columns, rows, err := shape(c.words, c.o)
		if columns != c.columns || rows != c.rows || (err != nil) != (c.columns == 0) {
			t.Errorf("%s: %dx%d, err %v, want %dx%d", name, columns, rows, err, c.columns, c.rows)
		}
	}
}

func TestRatioLevel(t *testing.T) {
	for want, level := range map[int]int{0: 1, 3: 1, 4: 2, 11: 3, 45: 4, 46: 5, 200: 6, 400: 7, 401: 8} {
		if got := ratioLevel(want); got != level {
			t.Errorf("%d words: level %d, want %d", want, got, level)
		}
	}
}

func TestEncodeErrors(t *testing.T) {
	if _, err := Encode(strings.Repeat("7", maxData+1), Options{MaxColumns: 30}); err == nil {
		t.Error("too much data must fail")
	}
	if s, err := Encode(strings.Repeat("7", maxData), Options{MaxColumns: 30}); err != nil || slices.ContainsFunc(s, func(r []bool) bool { return len(r) != len(s[0]) }) {
		t.Errorf("the largest symbol must work: %v", err)
	}
}
