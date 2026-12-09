//go:build !windows

package updater

import (
	"errors"
	"fmt"
	"os"
)

func cleanupOldBinary(_ string) {}

func replaceBinary(exePath, newBinPath string) error {
	if err := os.Chmod(newBinPath, 0o755); err != nil {
		return err
	}
	if err := os.Rename(newBinPath, exePath); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("permission denied replacing %s (try running with sudo: sudo mos upgrade)", exePath)
		}
		return err
	}
	return nil
}
