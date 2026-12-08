package settings

import (
	"context"
	"errors"
	"time"

	"github.com/xmhrnx/giode/v2"

	"crucible/internal/firewall"
	"crucible/internal/ui/components"
	"crucible/internal/ui/store"
)

// firewallRow says whether Windows Firewall lets other devices reach the
// web server, and adds a rule that does. Other platforms don't show it.
type firewallRow struct {
	s        *store.Store
	allow    *giode.ButtonElement
	recheck  *giode.ButtonElement
	status   firewall.Status
	err      error
	checking bool
	checked  bool
	busy     bool // waiting for the permission prompt
	rev      int  // drops the result of a check a newer one replaced
}

func newFirewallRow(s *store.Store) *firewallRow {
	f := &firewallRow{s: s}
	f.allow = components.NewButton(components.ButtonPrimary, "Allow", "unlock", f.allowAccess)
	f.recheck = components.NewButton(components.ButtonSecondary, "Check again", "refresh", f.refresh)
	return f
}

// refresh checks the firewall in the background.
func (f *firewallRow) refresh() {
	if !firewall.Supported {
		return
	}
	f.rev++
	rev := f.rev
	f.checking = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		st, err := firewall.Check(ctx)
		f.s.App.Post(func() {
			if rev != f.rev {
				return
			}
			f.status, f.err, f.checking, f.checked = st, err, false, true
		})
	}()
}

// allowAccess adds the firewall rule; Windows asks for permission first.
func (f *firewallRow) allowAccess() {
	if f.busy {
		return
	}
	f.busy = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		err := firewall.Allow(ctx)
		f.s.App.Post(func() {
			f.busy = false
			switch {
			case errors.Is(err, firewall.ErrCancelled):
				f.s.Toast(giode.ToastWarning, "Firewall not changed: Windows didn't get permission")
			case err != nil:
				f.s.Error(err)
			default:
				f.s.Toast(giode.ToastSuccess, "Devices on this network can connect now")
			}
			f.refresh()
		})
	}()
}

// View is the row, or nil where there's no firewall to check.
func (f *firewallRow) View() giode.Element {
	if !firewall.Supported {
		return nil
	}
	const scope = " Allow asks Windows for permission, then lets in devices on the local network only."
	var desc string
	control := giode.Element(f.allow)
	switch {
	case f.busy:
		desc = "Waiting for permission…"
		control = giode.Box(giode.Styles{})
	case f.checking && !f.checked:
		desc = "Checking whether other devices can get through…"
		control = giode.Box(giode.Styles{})
	case f.err != nil:
		desc = "Couldn't check the firewall (" + f.err.Error() + ")." + scope
	case f.status.Open:
		desc = "Other devices on this network can get through. If one still can't connect, check that it's on the same network and that no other security program blocks Crucible."
		control = f.recheck
	case f.status.Blocked:
		desc = "Blocks Crucible: other devices can't connect (Windows asked earlier and the answer was no)." + scope
	case f.status.Public:
		desc = "This network is set to Public, where Windows blocks other devices." + scope
	default:
		desc = "No rule lets other devices reach Crucible, so Windows blocks them." + scope
	}
	return settingRow("Windows Firewall", desc, control)
}
