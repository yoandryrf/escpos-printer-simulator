package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParsePrinterFlag(t *testing.T) {
	p, err := ParsePrinterFlag("name=bar,bind=10.0.0.251,port=9101,width=58,idle_timeout=2s,busy_policy=refuse,model=X,serial=S1")
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "bar" || p.Bind != "10.0.0.251" || p.Port != 9101 || p.Width != 58 ||
		p.IdleTimeout != 2*time.Second || p.BusyPolicy != "refuse" || p.Identity.Model != "X" || p.Identity.Serial != "S1" {
		t.Fatalf("got %+v", p)
	}
	for _, bad := range []string{"port=9100", "name=a,port=x", "name=a,color=red", "name=a,port"} {
		if _, err := ParsePrinterFlag(bad); err == nil {
			t.Errorf("%q: expected error", bad)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(nil)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP != "127.0.0.1:8080" || cfg.JobsDir != "./jobs" || cfg.Retention.Count != 500 || len(cfg.Printers) != 1 {
		t.Fatalf("got %+v", cfg)
	}
	p := cfg.Printers[0]
	if p.Name != "default" || p.Bind != "0.0.0.0" || p.Port != 9100 || p.Width != 80 ||
		p.IdleTimeout != 5*time.Second || p.BusyPolicy != "queue" || p.Identity.Maker != "EPSON" {
		t.Fatalf("got %+v", p)
	}
}

func TestLoadYAMLThenFlagsOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.yaml")
	yaml := `
http: ":9000"
retention: { count: 10, age: 72h }
printers:
  - name: kitchen
    port: 9100
  - name: bar
    port: 9101
    width: 58
    identity: { model: TM-T88V }
`
	if err := os.WriteFile(path, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load([]string{"--config", path, "--http", ":7000", "--printer", "name=kitchen,port=9200"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTP != ":7000" || cfg.Retention.Count != 10 || cfg.Retention.Age != 72*time.Hour {
		t.Fatalf("globals: %+v", cfg)
	}
	if len(cfg.Printers) != 2 || cfg.Printers[0].Port != 9200 || cfg.Printers[1].Identity.Model != "TM-T88V" || cfg.Printers[1].Width != 58 {
		t.Fatalf("printers: %+v", cfg.Printers)
	}
}

func TestLoadAllowedHosts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "c.yaml")
	if err := os.WriteFile(path, []byte("allowed_hosts: [printersim]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load([]string{"--config", path})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AllowedHosts) != 1 || cfg.AllowedHosts[0] != "printersim" {
		t.Fatalf("yaml: %+v", cfg.AllowedHosts)
	}
	cfg, err = Load([]string{"--config", path, "--allowed-hosts", "a.test, b.test"})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.AllowedHosts) != 2 || cfg.AllowedHosts[0] != "a.test" || cfg.AllowedHosts[1] != "b.test" {
		t.Fatalf("flag: %+v", cfg.AllowedHosts)
	}
}

func TestValidate(t *testing.T) {
	cases := map[string][]string{
		"duplicate name":     {"--printer", "name=a,port=9100", "--printer", "name=a,port=9101"},
		"duplicate address":  {"--printer", "name=a,port=9100", "--printer", "name=b,port=9100"},
		"bad width":          {"--printer", "name=a,width=70"},
		"bad busy policy":    {"--printer", "name=a,busy_policy=drop"},
		"bad name":           {"--printer", "name=a b"},
		"bad log level":      {"--log-level", "loud"},
		"negative retention": {"--retention-count", "-1"},
	}
	for name, args := range cases {
		if _, err := Load(args); err == nil {
			t.Errorf("%s: expected error", name)
		} else if strings.Contains(err.Error(), "flag provided but not defined") {
			t.Errorf("%s: wrong error %v", name, err)
		}
	}
}
