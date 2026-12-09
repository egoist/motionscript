package jsx

import (
	"strings"
	"testing"

	"github.com/MoeForge/moejs"
)

func TestTransformBasicAndLinePreservation(t *testing.T) {
	src := `import { Column, Text } from "motionscript"

type Props = {
  title: string
  items: Array<string>
}

const identity = <T,>(x: T): T => x
const constrained = <T extends string>(x: T): T => x

export function Scene({ title, items }: Props) {
  const ok = items.length < 10 && items.length > 0
  const check = identity<number>(42)
  const re = /<div>/g
  return (
    <Column
      width="100%"
      height="100%"
      gap={16}
      {...{ padding: 24 }}
      dark
    >
      {/* JSX comment */}
      <Text fontSize={48} color="#fff">
        Hello {title} &amp; world!
      </Text>
      <>
        {items.map((item) => (
          <Text key={item}>{item}</Text>
        ))}
      </>
    </Column>
  )
}`

	out, err := Transform("video.tsx", src)
	if err != nil {
		t.Fatalf("Transform failed: %v", err)
	}

	// Verify line count before appended import matches input 1:1.
	idx := strings.LastIndex(out, "\nimport { jsx as _jsx")
	if idx < 0 {
		t.Fatalf("expected appended jsx-runtime import, got:\n%s", out)
	}
	body := out[:idx]
	inLines := strings.Count(src, "\n")
	outLines := strings.Count(body, "\n")
	if inLines != outLines {
		t.Errorf("line count mismatch: input has %d newlines, transformed body has %d\n--- OUTPUT ---\n%s", inLines, outLines, out)
	}

	// Verify moejs.CompileTS accepts the transformed TypeScript (including hoisted trailing import)!
	if _, err := moejs.CompileTS("video.tsx", out); err != nil {
		t.Fatalf("moejs.CompileTS rejected transformed output: %v\n--- OUTPUT ---\n%s", err, out)
	}
}

func TestTransformNoJSXLeavesSourceUntouched(t *testing.T) {
	src := `export const x: Array<number> = [1, 2, 3]
export const lt = x.length < 5 && 1 > 0`
	out, err := Transform("plain.ts", src)
	if err != nil {
		t.Fatalf("Transform failed: %v", err)
	}
	if out != src {
		t.Errorf("expected untouched source, got:\n%s", out)
	}
}

func TestTransformNestedJSXInPropsAndTemplates(t *testing.T) {
	src := "export const el = <Card header={<Text>{`Frame ${1 < 2 ? 'ok' : 'no'}`}</Text>} />"
	out, err := Transform("nested.tsx", src)
	if err != nil {
		t.Fatalf("Transform failed: %v", err)
	}
	if _, err := moejs.CompileTS("nested.tsx", out); err != nil {
		t.Fatalf("moejs.CompileTS failed: %v\n%s", err, out)
	}
}

func TestTransformErrors(t *testing.T) {
	cases := []string{
		`const x = <Box></Text>`,
		`const x = <Box>`,
		`const x = <>hi</Box>`,
	}
	for _, src := range cases {
		if _, err := Transform("bad.tsx", src); err == nil {
			t.Errorf("expected error for %q", src)
		}
	}
}
