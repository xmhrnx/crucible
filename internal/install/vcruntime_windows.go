package install

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const vcRedistURL = "https://aka.ms/vs/17/release/vc_redist.x64.exe"

// ensureVCRuntime installs Microsoft's Visual C++ runtime, which the
// release is built against, when it's missing. Windows asks for
// permission.
func ensureVCRuntime(ctx context.Context, p *Progress) error {
	sys := filepath.Join(os.Getenv("SystemRoot"), "System32")
	if exists(filepath.Join(sys, "msvcp140.dll")) && exists(filepath.Join(sys, "vcruntime140_1.dll")) {
		return nil
	}
	exe, err := download(ctx, vcRedistURL, "vc_redist.x64.exe", "", p)
	if err != nil {
		return err
	}
	p.step("Checking the Visual C++ runtime's signature")
	signer, err := output(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command",
		"$s = Get-AuthenticodeSignature -LiteralPath '"+strings.ReplaceAll(exe, "'", "''")+"'; if ($s.Status -eq 'Valid') { $s.SignerCertificate.Subject }")
	if err != nil || !strings.Contains(signer, "O=Microsoft Corporation") {
		os.Remove(exe)
		return fmt.Errorf("the Visual C++ runtime download isn't signed by Microsoft; install it from %s", vcRedistURL)
	}
	p.step("Installing the Microsoft Visual C++ runtime (Windows may ask for permission)")
	cmd := exec.CommandContext(ctx, exe, "/install", "/passive", "/norestart")
	if err := cmd.Run(); err != nil {
		// 3010: installed, restart pending; 1638: a newer one is installed.
		if ee, ok := err.(*exec.ExitError); !ok || (ee.ExitCode() != 3010 && ee.ExitCode() != 1638) {
			return fmt.Errorf("the Visual C++ runtime install failed: %w", err)
		}
	}
	return nil
}

func exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
