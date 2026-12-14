//go:build windows

package launcher

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

/* Launcher — Windows native window opener
   Prefers Microsoft Edge --app mode so the guide opens as a dedicated desktop
   window without browser tabs or URL chrome. Falls back to the default system
   browser if Edge is not installed. */

func OpenAppWindow(url string) error {
	if edgePath := findEdge(); edgePath != "" {
		cmd := exec.Command(edgePath, "--app="+url, "--window-size=1360,880")
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		if err := cmd.Start(); err == nil {
			return nil
		}
	}

	cmd := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Start()
}

func findEdge() string {
	candidates := []string{
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(os.Getenv("LocalAppData"), "Microsoft", "Edge", "Application", "msedge.exe"),
	}
	for _, p := range candidates {
		if p == "" {
			continue
		}
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	if found, err := exec.LookPath("msedge.exe"); err == nil {
		return found
	}
	return ""
}
