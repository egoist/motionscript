//go:build windows

package updater

import (
	"fmt"
	"os"
)

func cleanupOldBinary(exePath string) {
	_ = os.Remove(exePath + ".old")
}

func replaceBinary(exePath, newBinPath string) error {
	oldPath := exePath + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(exePath, oldPath); err != nil {
		return fmt.Errorf("move current binary aside: %w", err)
	}
	if err := os.Rename(newBinPath, exePath); err != nil {
		// Roll back on failure
		_ = os.Rename(oldPath, exePath)
		return fmt.Errorf("install new binary: %w", err)
	}
	_ = os.Remove(oldPath) // may still be locked until process exits; cleaned on next run
	return nil
}
