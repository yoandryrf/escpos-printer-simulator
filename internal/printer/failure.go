package printer

import (
	"fmt"
	"runtime"
)

// Failure is the simulated network fault. Mode is none, refuse, blackhole, hang, slow, drop or delay;
// slow uses BytesPerSec, drop uses AfterBytes, delay uses Ms.
type Failure struct {
	Mode        string `json:"mode"`
	BytesPerSec int    `json:"bytes_per_sec,omitempty"`
	AfterBytes  int    `json:"after_bytes,omitempty"`
	Ms          int    `json:"ms,omitempty"`
}

// validate checks the mode and its parameter.
func (f Failure) validate() error {
	switch f.Mode {
	case "", "none", "refuse", "blackhole", "hang":
	case "slow":
		if f.BytesPerSec <= 0 {
			return fmt.Errorf("failure slow: bytes_per_sec must be > 0")
		}
	case "drop":
		if f.AfterBytes <= 0 {
			return fmt.Errorf("failure drop: after_bytes must be > 0")
		}
	case "delay":
		if f.Ms <= 0 {
			return fmt.Errorf("failure delay: ms must be > 0")
		}
	default:
		return fmt.Errorf("failure mode %q: want none, refuse, blackhole, hang, slow, drop or delay", f.Mode)
	}
	return nil
}

// firewallHint returns the OS command that drops SYNs to bind:port, plus the undo command.
// A user-space process cannot do this itself because the kernel completes the TCP handshake.
func firewallHint(goos, bind string, port int) string {
	specific := bind != "" && bind != "0.0.0.0" && bind != "::"
	switch goos {
	case "darwin":
		dst := "any"
		if specific {
			dst = bind
		}
		return fmt.Sprintf("echo \"block drop in quick proto tcp from any to %s port %d\" | sudo pfctl -a com.apple/printersim -f - && sudo pfctl -E\n# undo: sudo pfctl -a com.apple/printersim -F all", dst, port)
	case "windows":
		return fmt.Sprintf("netsh advfirewall firewall add rule name=printersim dir=in action=block protocol=TCP localport=%d\n# undo: netsh advfirewall firewall delete rule name=printersim", port)
	default:
		d := ""
		if specific {
			d = " -d " + bind
		}
		rule := fmt.Sprintf("INPUT -p tcp%s --dport %d -j DROP", d, port)
		return fmt.Sprintf("sudo iptables -I %s\n# undo: sudo iptables -D %s", rule, rule)
	}
}

// hostOS is runtime.GOOS; a variable so it is obvious where the hint's platform comes from.
var hostOS = runtime.GOOS
