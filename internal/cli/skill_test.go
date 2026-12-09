package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/motionscript/internal/skill"
)

func TestRunSkillStdout(t *testing.T) {
	var buf bytes.Buffer
	if err := runSkillTo(nil, &buf); err != nil {
		t.Fatalf("runSkillTo failed: %v", err)
	}
	got := buf.String()
	if got != skill.Content {
		t.Fatalf("stdout mismatch: got %d bytes, want %d bytes", len(got), len(skill.Content))
	}
	if !strings.HasPrefix(got, "---\nname: motionscript\n") {
		t.Fatalf("expected SKILL.md YAML frontmatter, got prefix: %q", got[:min(len(got), 64)])
	}
	for _, want := range []string{"defineVideo", "mos render", "mos still", "<Sequence", "<Audio"} {
		if !strings.Contains(got, want) {
			t.Errorf("expected skill content to mention %q", want)
		}
	}
}

func TestRunSkillWriteFile(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "skills", "motionscript", "SKILL.md")
	var buf bytes.Buffer
	if err := runSkillTo([]string{"-o", outPath}, &buf); err != nil {
		t.Fatalf("runSkillTo -o failed: %v", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("expected empty stdout when -o is set, got %d bytes", buf.Len())
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read written skill file: %v", err)
	}
	if string(raw) != skill.Content {
		t.Fatalf("written skill content mismatch")
	}
}
