// Package firewall checks whether the operating system's firewall lets
// other devices reach this program, and adds a rule that does. Only
// Windows has an implementation; elsewhere Supported is false.
package firewall

import "errors"

// RuleName is the display name of the rule Allow adds.
const RuleName = "Crucible web access"

// ErrCancelled means the user said no to the permission prompt.
var ErrCancelled = errors.New("the firewall wasn't changed: permission was refused")

// Status is what the firewall does with connections from other devices
// on the networks this computer is on now.
type Status struct {
	// Open: every current network lets connections in, because the
	// firewall is off there or a rule allows this program.
	Open bool
	// Blocked: a rule blocks this program (made when Windows asked
	// whether to allow it and the answer was Cancel).
	Blocked bool
	// Public: one of the networks is set to Public.
	Public bool
}

// rule is an enabled inbound rule for this program.
type rule struct {
	Action  string `json:"action"`  // Allow or Block
	Profile int    `json:"profile"` // 0 any, or bits of Domain 1, Private 2, Public 4
}

// profile is one of the firewall's three profiles.
type profile struct {
	Name    string `json:"name"` // Domain, Private or Public
	Enabled bool   `json:"enabled"`
}

// report is what the check script prints.
type report struct {
	Rules    []rule    `json:"rules"`
	Networks []string  `json:"networks"` // Public, Private or DomainAuthenticated
	Profiles []profile `json:"profiles"`
}

var profileBits = map[string]int{"Domain": 1, "DomainAuthenticated": 1, "Private": 2, "Public": 4}

// status works out whether connections get in on every current network.
// A block rule wins over an allow rule, as in Windows.
func (r report) status() Status {
	var st Status
	off := map[int]bool{}
	for _, p := range r.Profiles {
		off[profileBits[p.Name]] = !p.Enabled
	}
	covers := func(ru rule, bit int) bool { return ru.Profile == 0 || ru.Profile&bit != 0 }
	open := len(r.Networks) > 0
	for _, n := range r.Networks {
		bit := profileBits[n]
		if n == "Public" {
			st.Public = true
		}
		if off[bit] {
			continue
		}
		allowed, blocked := false, false
		for _, ru := range r.Rules {
			if !covers(ru, bit) {
				continue
			}
			switch ru.Action {
			case "Allow":
				allowed = true
			case "Block":
				blocked = true
			}
		}
		if blocked {
			st.Blocked = true
		}
		if blocked || !allowed {
			open = false
		}
	}
	st.Open = open
	return st
}
