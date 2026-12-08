package firewall

import "testing"

func TestStatus(t *testing.T) {
	on := []profile{{"Domain", true}, {"Private", true}, {"Public", true}}
	cases := []struct {
		name string
		r    report
		want Status
	}{
		{"no rule", report{Networks: []string{"Private"}, Profiles: on}, Status{}},
		{"allowed on private", report{Rules: []rule{{"Allow", 2}}, Networks: []string{"Private"}, Profiles: on}, Status{Open: true}},
		{"allowed on private, network is public", report{Rules: []rule{{"Allow", 2}}, Networks: []string{"Public"}, Profiles: on}, Status{Public: true}},
		{"allowed everywhere", report{Rules: []rule{{"Allow", 0}}, Networks: []string{"Public"}, Profiles: on}, Status{Open: true, Public: true}},
		{"block wins", report{Rules: []rule{{"Allow", 0}, {"Block", 4}}, Networks: []string{"Public"}, Profiles: on}, Status{Blocked: true, Public: true}},
		{"block on another profile", report{Rules: []rule{{"Allow", 2}, {"Block", 4}}, Networks: []string{"Private"}, Profiles: on}, Status{Open: true}},
		{"firewall off", report{Networks: []string{"Public"}, Profiles: []profile{{"Public", false}}}, Status{Open: true, Public: true}},
		{"domain network", report{Rules: []rule{{"Allow", 1}}, Networks: []string{"DomainAuthenticated"}, Profiles: on}, Status{Open: true}},
		{"one of two networks closed", report{Rules: []rule{{"Allow", 2}}, Networks: []string{"Private", "Public"}, Profiles: on}, Status{Public: true}},
		{"no network", report{Rules: []rule{{"Allow", 0}}, Profiles: on}, Status{}},
	}
	for _, c := range cases {
		if got := c.r.status(); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}
