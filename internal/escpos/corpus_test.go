package escpos

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// TestCorpus decodes every ticket in $PRINTERSIM_CORPUS and fails on any internal decoder error.
// It logs how often each warning name appears so unexpected commands can be investigated.
func TestCorpus(t *testing.T) {
	dir := os.Getenv("PRINTERSIM_CORPUS")
	if dir == "" {
		t.Skip("set PRINTERSIM_CORPUS to a directory of .bin tickets")
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.bin"))
	counts := map[string]int{}
	example := map[string]string{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, op := range Decode(data) {
			if op.Name == "decoder error" {
				t.Errorf("%s offset %d: %s", f, op.Offset, op.Warning)
			}
			if op.Warning != "" {
				counts[op.Name]++
				if example[op.Name] == "" {
					example[op.Name] = fmt.Sprintf("%s@%d", filepath.Base(f), op.Offset)
				}
			}
		}
	}
	names := make([]string, 0, len(counts))
	for n := range counts {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return counts[names[i]] > counts[names[j]] })
	t.Logf("%d tickets", len(files))
	for _, n := range names {
		t.Logf("%6d  %-40s e.g. %s", counts[n], n, example[n])
	}
}
