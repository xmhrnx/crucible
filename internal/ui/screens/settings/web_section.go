package settings

import (
	"fmt"
	"strings"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
	"crucible/internal/ui/theme"
	"crucible/internal/webui"
)

// webSection turns the web server on and off and sets its port, who may
// connect, and its password.
type webSection struct {
	s        *store.Store
	enabled  *giode.SwitchElement
	lan      *giode.SwitchElement
	port     *giode.NumberInputElement
	password *giode.InputElement
	save     *giode.ButtonElement
	firewall *firewallRow
	// portRev ignores port changes superseded within the debounce.
	portRev int
}

func newWebSection(s *store.Store) *webSection {
	w := &webSection{s: s, firewall: newFirewallRow(s)}
	cfg := &s.Settings.Web
	w.enabled = giode.Input.Switch("").OnChange(func(on bool) {
		cfg.Enabled = on
		s.SaveSettings()
		s.ApplyWeb()
		w.checkFirewall()
	})
	w.enabled.SetChecked(cfg.Enabled)
	w.lan = giode.Input.Switch("").OnChange(func(on bool) {
		cfg.LAN = on
		s.SaveSettings()
		s.ApplyWeb()
		w.checkFirewall()
	})
	w.lan.SetChecked(cfg.LAN)
	w.checkFirewall()
	w.port = giode.Input.Number(float64(cfg.Port), theme.Field().With(giode.Styles{Width: 160})).
		Decimals(0).Range(1024, 65535).Step(1).OnChange(func(v float64) {
		// Typing a port changes it digit by digit; restart once typing stops.
		w.portRev++
		rev := w.portRev
		time.AfterFunc(800*time.Millisecond, func() {
			s.App.Post(func() {
				if rev != w.portRev || int(v) == cfg.Port {
					return
				}
				cfg.Port = int(v)
				s.SaveSettings()
				s.ApplyWeb()
			})
		})
	})
	w.password = giode.Input.Text("New password", theme.Field().With(giode.Styles{Width: 220})).Password(true)
	w.save = components.NewButton(components.ButtonSecondary, "Save", "lock", func() {
		pw := w.password.Text()
		if err := s.SetWebPassword(pw); err != nil {
			s.Error(err)
			return
		}
		w.password.SetText("")
		if strings.TrimSpace(pw) == "" {
			s.Toast(giode.ToastWarning, "Password removed: anyone who can reach the server can use it")
		} else {
			s.Toast(giode.ToastSuccess, "Password set; browsers sign in again")
		}
	})
	return w
}

func (w *webSection) View() giode.Element {
	s, cfg := w.s, w.s.Settings.Web
	pwDesc := "Browsers ask for it once. No password is set: anyone who can reach the server can generate images and see your outputs."
	if s.HasWebPassword() {
		pwDesc = "A password is set. Enter a new one to replace it, or save an empty field to remove it."
	}
	rows := []giode.Element{
		settingRow("Web server", w.status(), w.enabled),
		settingRow("Allow other devices", "Phones, tablets and computers on this network can connect. Off: only browsers on this computer.", w.lan),
	}
	if fw := w.firewallView(); fw != nil {
		rows = append(rows, fw)
	}
	rows = append(rows,
		settingRow("Port", fmt.Sprintf("The address ends in :%d. Change it if another program uses that port.", cfg.Port), w.port),
		settingRow("Password", pwDesc, giode.Row(giode.Styles{Gap: 8, Align: giode.AlignCenter}, w.password, w.save)),
	)
	return components.Section("Web access", w.links(), rows...)
}

// links are Copy buttons for the addresses browsers open.
func (w *webSection) links() giode.Element {
	urls := w.urls()
	if len(urls) == 0 {
		return nil
	}
	return components.TextLink("settings", "copyweb", "Copy link", func() {
		w.s.App.SetClipboard(urls[0])
		w.s.Toast(giode.ToastSuccess, "Copied %s", urls[0])
	})
}

// checkFirewall looks at the firewall when other devices are meant to
// connect.
func (w *webSection) checkFirewall() {
	if cfg := w.s.Settings.Web; cfg.Enabled && cfg.LAN {
		w.firewall.refresh()
	}
}

// firewallView is the firewall row while other devices may connect, or
// nil.
func (w *webSection) firewallView() giode.Element {
	if cfg := w.s.Settings.Web; !cfg.Enabled || !cfg.LAN {
		return nil
	}
	return w.firewall.View()
}

func (w *webSection) urls() []string {
	web := w.s.Web
	if web == nil || !web.Running() {
		return nil
	}
	if web.LAN() {
		if urls := webui.Addresses(web.Port()); len(urls) > 0 {
			return urls
		}
	}
	return []string{fmt.Sprintf("http://127.0.0.1:%d", web.Port())}
}

// status says where to open the app, or why it can't be opened.
func (w *webSection) status() string {
	s, web := w.s, w.s.Web
	cfg := s.Settings.Web
	switch {
	case !cfg.Enabled:
		return "Off. Turn it on to use Crucible from a browser: generate, follow the queue and browse outputs from another device."
	case web == nil:
		return "Starting…"
	case web.Err() != nil:
		return "Couldn't start: " + web.Err().Error() + "."
	case !web.Running():
		return "Starting…"
	}
	urls := w.urls()
	where := "Open " + strings.Join(urls, " or ")
	switch {
	case web.LAN() && len(webui.Addresses(web.Port())) == 0:
		where += fmt.Sprintf(" on this computer. No local network address was found; other devices use this computer's address with port %d.", web.Port())
	case web.LAN():
		where += " in a browser on any device on this network."
	default:
		where += " in a browser on this computer."
	}
	if n := web.Clients(); n > 0 {
		where += fmt.Sprintf(" %d browser%s connected.", n, map[bool]string{true: "s", false: ""}[n > 1])
	}
	return where
}
