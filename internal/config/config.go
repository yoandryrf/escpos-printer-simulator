// Package config loads printersim settings from defaults, an optional YAML file and CLI flags.
package config

import (
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Identity holds the strings a printer reports for GS I.
type Identity struct {
	Model    string `yaml:"model" json:"model"`
	Firmware string `yaml:"firmware" json:"firmware"`
	Maker    string `yaml:"maker" json:"maker"`
	Serial   string `yaml:"serial" json:"serial"`
}

// Printer configures one virtual printer.
type Printer struct {
	Name        string        `yaml:"name"`
	Bind        string        `yaml:"bind"`
	Port        int           `yaml:"port"`
	Width       int           `yaml:"width"`
	IdleTimeout time.Duration `yaml:"idle_timeout"`
	BusyPolicy  string        `yaml:"busy_policy"`
	Identity    Identity      `yaml:"identity"`
}

// Retention limits how many jobs are kept per printer and for how long. Zero disables a limit.
type Retention struct {
	Count int           `yaml:"count"`
	Age   time.Duration `yaml:"age"`
}

// Config is the full runtime configuration.
type Config struct {
	HTTP          string    `yaml:"http"`
	AllowedHosts  []string  `yaml:"allowed_hosts"`
	JobsDir       string    `yaml:"jobs_dir"`
	Retention     Retention `yaml:"retention"`
	ConsoleRender bool      `yaml:"console_render"`
	LogLevel      string    `yaml:"log_level"`
	Printers      []Printer `yaml:"printers"`
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Defaults returns the global settings used before YAML and flags are applied.
func Defaults() Config {
	return Config{HTTP: "127.0.0.1:8080", JobsDir: "./jobs", Retention: Retention{Count: 500}, LogLevel: "info"}
}

type printerFlags []Printer

func (f *printerFlags) String() string { return strconv.Itoa(len(*f)) }

// Set parses one --printer value and appends it.
func (f *printerFlags) Set(s string) error {
	p, err := ParsePrinterFlag(s)
	if err != nil {
		return err
	}
	*f = append(*f, p)
	return nil
}

// Load builds the configuration from args: defaults, then the --config YAML file, then explicit flags.
// A --printer with the same name as a YAML printer replaces it. Missing printer fields get defaults.
func Load(args []string) (Config, error) {
	cfg := Defaults()
	fs := flag.NewFlagSet("printersim", flag.ContinueOnError)
	configPath := fs.String("config", "", "YAML config file")
	httpAddr := fs.String("http", cfg.HTTP, "UI/API listen address (\":8080\" opens it to the network)")
	allowedHosts := fs.String("allowed-hosts", "", "extra host names the UI/API answers to, comma-separated")
	jobsDir := fs.String("jobs-dir", cfg.JobsDir, "directory for stored jobs")
	retCount := fs.Int("retention-count", cfg.Retention.Count, "max jobs kept per printer (0 = unlimited)")
	retAge := fs.Duration("retention-age", 0, "max job age, e.g. 72h (0 = unlimited)")
	consoleRender := fs.Bool("console-render", false, "print a plain-text render of each job")
	logLevel := fs.String("log-level", cfg.LogLevel, "debug, info, warn or error")
	var printers printerFlags
	fs.Var(&printers, "printer", "virtual printer, e.g. name=kitchen,port=9100 (repeatable)")
	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}
	if *configPath != "" {
		data, err := os.ReadFile(*configPath)
		if err != nil {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
		if err := yaml.Unmarshal(data, &cfg); err != nil {
			return Config{}, fmt.Errorf("parse config %s: %w", *configPath, err)
		}
	}
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "http":
			cfg.HTTP = *httpAddr
		case "allowed-hosts":
			cfg.AllowedHosts = splitList(*allowedHosts)
		case "jobs-dir":
			cfg.JobsDir = *jobsDir
		case "retention-count":
			cfg.Retention.Count = *retCount
		case "retention-age":
			cfg.Retention.Age = *retAge
		case "console-render":
			cfg.ConsoleRender = *consoleRender
		case "log-level":
			cfg.LogLevel = *logLevel
		}
	})
	seen := map[string]bool{}
	for _, p := range printers {
		if seen[p.Name] {
			return Config{}, fmt.Errorf("printer name %q used twice in --printer flags", p.Name)
		}
		seen[p.Name] = true
		cfg.Printers = upsert(cfg.Printers, p)
	}
	if len(cfg.Printers) == 0 {
		cfg.Printers = []Printer{{Name: "default"}}
	}
	for i := range cfg.Printers {
		cfg.Printers[i] = withDefaults(cfg.Printers[i])
	}
	return cfg, Validate(cfg)
}

// splitList splits a comma-separated flag value, trimming spaces and dropping empty items.
func splitList(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// ParsePrinterFlag parses "name=kitchen,port=9100,..." into a Printer. Only name is required.
func ParsePrinterFlag(s string) (Printer, error) {
	var p Printer
	for _, kv := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(kv), "=")
		if !ok {
			return p, fmt.Errorf("printer %q: expected key=value, got %q", s, kv)
		}
		var err error
		switch k {
		case "name":
			p.Name = v
		case "bind":
			p.Bind = v
		case "port":
			p.Port, err = strconv.Atoi(v)
		case "width":
			p.Width, err = strconv.Atoi(v)
		case "idle_timeout":
			p.IdleTimeout, err = time.ParseDuration(v)
		case "busy_policy":
			p.BusyPolicy = v
		case "model":
			p.Identity.Model = v
		case "firmware":
			p.Identity.Firmware = v
		case "maker":
			p.Identity.Maker = v
		case "serial":
			p.Identity.Serial = v
		default:
			return p, fmt.Errorf("printer %q: unknown key %q", s, k)
		}
		if err != nil {
			return p, fmt.Errorf("printer %q: bad %s: %w", s, k, err)
		}
	}
	if p.Name == "" {
		return p, fmt.Errorf("printer %q: name is required", s)
	}
	return p, nil
}

// upsert replaces the printer with p's name, or appends p.
func upsert(list []Printer, p Printer) []Printer {
	for i := range list {
		if list[i].Name == p.Name {
			list[i] = p
			return list
		}
	}
	return append(list, p)
}

// withDefaults fills unset printer fields.
func withDefaults(p Printer) Printer {
	if p.Bind == "" {
		p.Bind = "0.0.0.0"
	}
	if p.Port == 0 {
		p.Port = 9100
	}
	if p.Width == 0 {
		p.Width = 80
	}
	if p.IdleTimeout == 0 {
		p.IdleTimeout = 5 * time.Second
	}
	if p.BusyPolicy == "" {
		p.BusyPolicy = "queue"
	}
	if p.Identity.Model == "" {
		p.Identity.Model = "TM-T20II"
	}
	if p.Identity.Firmware == "" {
		p.Identity.Firmware = "1.00"
	}
	if p.Identity.Maker == "" {
		p.Identity.Maker = "EPSON"
	}
	if p.Identity.Serial == "" {
		p.Identity.Serial = "SIM-" + strings.ToUpper(p.Name)
	}
	return p
}

// Validate reports the first invalid setting in cfg.
func Validate(cfg Config) error {
	switch cfg.LogLevel {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("log-level %q: want debug, info, warn or error", cfg.LogLevel)
	}
	if cfg.Retention.Count < 0 || cfg.Retention.Age < 0 {
		return errors.New("retention values must not be negative")
	}
	names := map[string]bool{}
	addrs := map[string]string{}
	for _, p := range cfg.Printers {
		if !namePattern.MatchString(p.Name) {
			return fmt.Errorf("printer name %q: use letters, digits, '-' or '_'", p.Name)
		}
		if names[p.Name] {
			return fmt.Errorf("printer name %q used twice", p.Name)
		}
		names[p.Name] = true
		if p.Width != 58 && p.Width != 80 {
			return fmt.Errorf("printer %s: width %d: want 58 or 80", p.Name, p.Width)
		}
		if p.BusyPolicy != "queue" && p.BusyPolicy != "refuse" {
			return fmt.Errorf("printer %s: busy_policy %q: want queue or refuse", p.Name, p.BusyPolicy)
		}
		if p.Port < 1 || p.Port > 65535 {
			return fmt.Errorf("printer %s: port %d out of range", p.Name, p.Port)
		}
		addr := net.JoinHostPort(p.Bind, strconv.Itoa(p.Port))
		if other, ok := addrs[addr]; ok {
			return fmt.Errorf("printers %s and %s both use %s", other, p.Name, addr)
		}
		addrs[addr] = p.Name
	}
	return nil
}
