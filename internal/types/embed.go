package types

import (
	_ "embed"
	"os"
	"path/filepath"
)

//go:embed motionscript.d.ts
var MotionScriptDTS string

//go:embed jsx-runtime.d.ts
var JSXRuntimeDTS string

// WriteToDir writes motionscript.d.ts and jsx-runtime.d.ts into <dir>/.motionscript/.
func WriteToDir(dir string) (string, error) {
	outDir := filepath.Join(dir, ".motionscript")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(outDir, "motionscript.d.ts"), []byte(MotionScriptDTS), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(outDir, "jsx-runtime.d.ts"), []byte(JSXRuntimeDTS), 0o644); err != nil {
		return "", err
	}
	return outDir, nil
}
