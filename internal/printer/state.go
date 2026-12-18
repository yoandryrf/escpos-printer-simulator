package printer

import "fmt"

// State is the set of printer conditions a client can observe. Error is none, recoverable or unrecoverable.
type State struct {
	Online       bool   `json:"online"`
	CoverOpen    bool   `json:"cover_open"`
	PaperNearEnd bool   `json:"paper_near_end"`
	PaperOut     bool   `json:"paper_out"`
	DrawerOpen   bool   `json:"drawer_open"`
	Error        string `json:"error"`
}

// Offline reports whether the printer stops printing in this state.
func (s State) Offline() bool { return !s.Online || s.CoverOpen || s.PaperOut || s.Error != "none" }

// StatePatch changes only the non-nil fields.
type StatePatch struct {
	Online       *bool   `json:"online,omitempty"`
	CoverOpen    *bool   `json:"cover_open,omitempty"`
	PaperNearEnd *bool   `json:"paper_near_end,omitempty"`
	PaperOut     *bool   `json:"paper_out,omitempty"`
	DrawerOpen   *bool   `json:"drawer_open,omitempty"`
	Error        *string `json:"error,omitempty"`
}

// validate rejects unknown error values.
func (sp StatePatch) validate() error {
	if sp.Error != nil {
		switch *sp.Error {
		case "none", "recoverable", "unrecoverable":
		default:
			return fmt.Errorf("state.error %q: want none, recoverable or unrecoverable", *sp.Error)
		}
	}
	return nil
}

// apply returns s with the patch applied.
func (s State) apply(sp StatePatch) State {
	set := func(dst *bool, v *bool) {
		if v != nil {
			*dst = *v
		}
	}
	set(&s.Online, sp.Online)
	set(&s.CoverOpen, sp.CoverOpen)
	set(&s.PaperNearEnd, sp.PaperNearEnd)
	set(&s.PaperOut, sp.PaperOut)
	set(&s.DrawerOpen, sp.DrawerOpen)
	if sp.Error != nil {
		s.Error = *sp.Error
	}
	return s
}
