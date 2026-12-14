//go:build !windows

package launcher

import (
	"os/exec"
	"runtime"
)

/* Launcher — Non-Windows browser opener
   Used during local Linux/macOS development and verification runs. */

func OpenAppWindow(url string) error {
	if runtime.GOOS == "darwin" {
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}
