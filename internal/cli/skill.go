package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/egoist/motionscript/internal/skill"
)

func runSkill(args []string) error {
	return runSkillTo(args, os.Stdout)
}

func runSkillTo(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("skill", flag.ContinueOnError)
	var output string
	fs.StringVar(&output, "o", "", "write agent skill markdown to file instead of stdout")
	fs.StringVar(&output, "output", "", "write agent skill markdown to file instead of stdout")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: mos skill [-o path/to/SKILL.md]\n\nPrint the MotionScript agent skill (SKILL.md) to stdout so coding agents can learn mos quickly.\n\nOptions:\n")
		fs.PrintDefaults()
	}

	if _, err := parseInterleavedFlags(fs, args); err != nil {
		return err
	}

	if output == "" {
		_, err := io.WriteString(stdout, skill.Content)
		return err
	}

	if dir := filepath.Dir(output); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	if err := os.WriteFile(output, []byte(skill.Content), 0o644); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "Wrote agent skill to %s\n", output)
	return nil
}
