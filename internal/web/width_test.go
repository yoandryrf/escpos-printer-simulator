package web

import (
	"image/png"
	"net/http"
	"strings"
	"testing"
)

// pngWidth returns the width in pixels of the PNG served at path.
func (e *env) pngWidth(t *testing.T, path string) int {
	t.Helper()
	res := e.get(t, path, nil)
	defer res.Body.Close()
	img, err := png.DecodeConfig(res.Body)
	if err != nil {
		t.Fatalf("%s: status %d: %v", path, res.StatusCode, err)
	}
	return img.Width
}

func TestPreviewWidth(t *testing.T) {
	e := newEnv(t) // a 58 mm printer
	line := strings.Repeat("x", 48)
	// The line fills 80 mm paper; the move to dot 400 only fits on 80 mm paper.
	path := "/api/jobs/" + e.printJob(t, line+"\n\x1b$\x90\x01y\n").ID

	for query, want := range map[string]struct {
		dots     int
		oneLine  bool
		warnings int
	}{
		"":          {384, false, 1},
		"?width=58": {384, false, 1},
		"?width=80": {576, true, 0},
	} {
		if got := e.pngWidth(t, path+"/png"+query); got != want.dots {
			t.Errorf("%q: image is %d px wide, want %d", query, got, want.dots)
		}
		var d jobDetail
		e.get(t, path+query, &d)
		if got := strings.Contains(d.Text, line); got != want.oneLine {
			t.Errorf("%q: line kept whole = %v, want %v: %q", query, got, want.oneLine, d.Text)
		}
		if len(d.RenderWarnings) != want.warnings {
			t.Errorf("%q: warnings %q, want %d", query, d.RenderWarnings, want.warnings)
		}
	}
}

func TestPreviewWidthErrors(t *testing.T) {
	e := newEnv(t)
	path := "/api/jobs/" + e.printJob(t, "Hello\n").ID
	for _, p := range []string{path, path + "/png"} {
		for _, width := range []string{"0", "-58", "72", "abc"} {
			res := e.get(t, p+"?width="+width, nil)
			res.Body.Close()
			if res.StatusCode != http.StatusBadRequest {
				t.Errorf("%s?width=%s: status %d, want 400", p, width, res.StatusCode)
			}
		}
	}
}
