package firewall

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"

	"crucible/internal/procattr"
)

// Supported reports whether this platform's firewall can be checked.
const Supported = true

// errorCancelled is ERROR_CANCELLED, the exit code for a refused prompt.
const errorCancelled = 1223

// rulesFor lists the inbound rules for $exe. Rules made by Windows'
// "Allow access" prompt store the program's path, sometimes with
// environment variables in it.
const rulesFor = `Get-NetFirewallApplicationFilter -PolicyStore ActiveStore |
  Where-Object { $_.Program -and ([Environment]::ExpandEnvironmentVariables($_.Program) -ieq $exe) } |
  Get-NetFirewallRule |
  Where-Object { [string]$_.Direction -eq 'Inbound' -and [string]$_.Enabled -eq 'True' }`

// checkScript prints the program's rules, the current networks' types
// and which firewall profiles are on, as JSON. It needs no permission.
const checkScript = `$ErrorActionPreference = 'Stop'
$rules = @(` + rulesFor + ` | ForEach-Object { @{ action = [string]$_.Action; profile = [int]$_.Profile } })
$networks = @(Get-NetConnectionProfile -ErrorAction SilentlyContinue | ForEach-Object { [string]$_.NetworkCategory })
$profiles = @(Get-NetFirewallProfile -PolicyStore ActiveStore | ForEach-Object { @{ name = [string]$_.Name; enabled = [string]$_.Enabled -eq 'True' } })
@{ rules = $rules; networks = $networks; profiles = $profiles } | ConvertTo-Json -Compress -Depth 4`

// allowScript removes the rules that block the program (and an older
// rule of ours), then lets web and mDNS requests in from the local subnet on
// every network type, so a network marked Public works too while the
// wider internet stays out. It runs elevated; errors go to $errFile.
const allowScript = `$ErrorActionPreference = 'Stop'
try {
  Get-NetFirewallApplicationFilter -PolicyStore PersistentStore |
    Where-Object { $_.Program -and ([Environment]::ExpandEnvironmentVariables($_.Program) -ieq $exe) } |
    Get-NetFirewallRule |
    Where-Object { [string]$_.Direction -eq 'Inbound' -and ([string]$_.Action -eq 'Block' -or $_.DisplayName -eq $name) } |
    Remove-NetFirewallRule
  New-NetFirewallRule -DisplayName $name -Description 'Lets devices on the local network open Crucible in a browser.' ` +
	`-Direction Inbound -Action Allow -Program $exe -Protocol TCP -RemoteAddress LocalSubnet -Profile Any | Out-Null
  New-NetFirewallRule -DisplayName $name -Description 'Lets nearby devices discover Crucible via mDNS.' ` +
	`-Direction Inbound -Action Allow -Program $exe -Protocol UDP -LocalPort 5353 -RemoteAddress LocalSubnet -Profile Any | Out-Null
} catch {
  $_.Exception.Message | Out-File -Encoding utf8 -LiteralPath $errFile
  exit 1
}`

// Check reports what the firewall does with connections to this program.
func Check(ctx context.Context) (Status, error) {
	exe, err := program()
	if err != nil {
		return Status{}, err
	}
	out, err := powershell(ctx, "$exe = "+quote(exe)+"\n"+checkScript)
	if err != nil {
		return Status{}, err
	}
	var r report
	if err := json.Unmarshal(out, &r); err != nil {
		return Status{}, fmt.Errorf("reading the firewall's rules: %w", err)
	}
	return r.status(), nil
}

// Allow lets other devices on the local network connect to this program.
// Windows asks the user for permission; ErrCancelled means they said no.
func Allow(ctx context.Context) error {
	exe, err := program()
	if err != nil {
		return err
	}
	errFile := filepath.Join(os.TempDir(), "crucible-firewall-error.txt")
	_ = os.Remove(errFile)
	inner := "$exe = " + quote(exe) + "\n$name = " + quote(RuleName) + "\n$errFile = " + quote(errFile) + "\n" + allowScript
	// Start-Process -Verb RunAs shows the permission prompt and throws
	// when it's refused.
	outer := `try {
  $p = Start-Process powershell -Verb RunAs -Wait -PassThru -WindowStyle Hidden -ArgumentList '-NoProfile','-NonInteractive','-EncodedCommand','` + encode(inner) + `'
  exit $p.ExitCode
} catch { exit ` + strconv.Itoa(errorCancelled) + ` }`
	_, err = powershell(ctx, outer)
	var ee *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ee) && ee.ExitCode() == errorCancelled:
		return ErrCancelled
	}
	if b, rerr := os.ReadFile(errFile); rerr == nil {
		_ = os.Remove(errFile)
		msg := strings.TrimSpace(strings.TrimPrefix(string(b), "\ufeff"))
		if msg != "" {
			return fmt.Errorf("changing the firewall: %s", msg)
		}
	}
	return fmt.Errorf("changing the firewall: %w", err)
}

// program is this executable's full path, as firewall rules name it.
func program() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("finding the app's path: %w", err)
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return exe, nil
}

// powershell runs script without a console window and returns its output.
// The script goes in encoded, so paths with quotes or spaces stay intact.
func powershell(ctx context.Context, script string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-EncodedCommand", encode(script))
	procattr.Hide(cmd)
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() != errorCancelled && len(ee.Stderr) > 0 {
		return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(ee.Stderr)))
	}
	return out, err
}

// encode is PowerShell's -EncodedCommand form: base64 of UTF-16LE.
func encode(s string) string {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2*len(u))
	for i, c := range u {
		binary.LittleEndian.PutUint16(b[2*i:], c)
	}
	return base64.StdEncoding.EncodeToString(b)
}

// quote is s as a PowerShell single-quoted string.
func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}
