package types

import (
	_ "embed"
	"os"
	"path/filepath"
)

//go:embed jsframe.d.ts
var JSFrameDTS string

//go:embed jsx-runtime.d.ts
var JSXRuntimeDTS string

// WriteToDir writes jsframe.d.ts and jsx-runtime.d.ts into <dir>/.jsframe/.
func WriteToDir(dir string) (string, error) {
	outDir := filepath.Join(dir, ".jsframe")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(outDir, "jsframe.d.ts"), []byte(JSFrameDTS), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(outDir, "jsx-runtime.d.ts"), []byte(JSXRuntimeDTS), 0o644); err != nil {
		return "", err
	}
	return outDir, nil
}
