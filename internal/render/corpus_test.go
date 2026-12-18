package render

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/yoandryrf/network-printer-simulator/internal/escpos"
)

// TestCorpus renders every ticket in $PRINTERSIM_CORPUS as text and image; it fails on panics.
func TestCorpus(t *testing.T) {
	dir := os.Getenv("PRINTERSIM_CORPUS")
	if dir == "" {
		t.Skip("set PRINTERSIM_CORPUS to a directory of .bin tickets")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.bin"))
	warned := 0
	for _, f := range files {
		data, _ := os.ReadFile(f)
		ops := escpos.Decode(data)
		Text(ops, 80)
		if _, w := Image(ops, 80); len(w) > 0 {
			warned++
			if warned <= 10 {
				t.Logf("%s: %v", filepath.Base(f), w)
			}
		}
	}
	t.Logf("%d tickets rendered, %d with render warnings", len(files), warned)
}

// FuzzRender checks that rendering never panics for any decodable input.
func FuzzRender(f *testing.F) {
	f.Add([]byte("\x1d!\x77\x1b{\x01\x1dB\x01Hi\t\x1bD\x00\t\n\x1dk\x49\x03{C\x63"))
	f.Fuzz(func(t *testing.T, data []byte) {
		ops := escpos.Decode(data)
		Text(ops, 58)
		Image(ops, 58)
	})
}
