package escpos

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

// fixtures returns every .bin under the testdata subdirectories.
func fixtures(t *testing.T) []string {
	files, _ := filepath.Glob("../../testdata/*/*.bin")
	if len(files) == 0 {
		t.Fatal("no fixtures in testdata/")
	}
	return files
}

// compareGolden checks got against path, or rewrites path with -update.
func compareGolden(t *testing.T, path string, got []byte) {
	t.Helper()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s: run go test ./internal/escpos ./internal/render -update", path)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from output; review the change, then run with -update", path)
	}
}

func TestGoldenOps(t *testing.T) {
	for _, f := range fixtures(t) {
		t.Run(filepath.Base(f), func(t *testing.T) {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			ops := Decode(data)
			for _, op := range ops {
				if op.Name == "decoder error" {
					t.Errorf("offset %d: %s", op.Offset, op.Warning)
				}
			}
			got, _ := json.MarshalIndent(ops, "", " ")
			compareGolden(t, strings.TrimSuffix(f, ".bin")+".ops.json", append(got, '\n'))
		})
	}
}
