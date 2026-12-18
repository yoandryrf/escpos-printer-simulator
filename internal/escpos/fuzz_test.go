package escpos

import (
	"os"
	"path/filepath"
	"testing"
)

// FuzzDecoder checks that any input, split at any point, decodes without internal errors
// and that ops never overlap or run past the input.
func FuzzDecoder(f *testing.F) {
	files, _ := filepath.Glob("../../testdata/*/*.bin")
	for _, file := range files {
		if data, err := os.ReadFile(file); err == nil && len(data) < 8192 {
			f.Add(data, uint16(len(data)/2))
		}
	}
	f.Add([]byte("\x1b@\x1dv0\x00\xff\xff\xff\xff"), uint16(3))
	f.Fuzz(func(t *testing.T, data []byte, split uint16) {
		cut := int(split) % (len(data) + 1)
		d := NewDecoder()
		ops := append(d.Feed(data[:cut]), d.Feed(data[cut:])...)
		ops = append(ops, d.Close()...)
		end := 0
		for _, op := range ops {
			if op.Name == "decoder error" {
				t.Fatalf("internal error at %d: %s", op.Offset, op.Warning)
			}
			if op.Offset < end || op.Offset+op.Len > len(data) {
				t.Fatalf("op %q at %d len %d overlaps or overruns (end %d, input %d)", op.Name, op.Offset, op.Len, end, len(data))
			}
			end = op.Offset + op.Len
		}
	})
}
