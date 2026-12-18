package utils

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"time"
)

func OpenBrowser(ctx context.Context, page string) error {
	var name string
	var args []string
	switch runtime.GOOS {
	case "windows":
		name, args = "rundll32.exe", []string{"url.dll,FileProtocolHandler", page}
	case "darwin":
		name, args = "open", []string{page}
	case "linux":
		name, args = "xdg-open", []string{page}
	default:
		return fmt.Errorf("automatic browser opening is not supported on %s", runtime.GOOS)
	}
	openCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := exec.CommandContext(openCtx, name, args...).Run(); err != nil {
		return fmt.Errorf("open browser: %w", err)
	}
	return nil
}
