package color

import (
	"testing"

	"github.com/egoist/mygo/style"
)

func TestParseColors(t *testing.T) {
	tests := []struct {
		in   string
		want style.Color
	}{
		{"#fff", style.RGB(255, 255, 255)},
		{"#0b1120", style.RGB(11, 17, 32)},
		{"#22d3ee80", style.RGBA(34, 211, 238, float32(0x80)/255)},
		{"transparent", style.Transparent},
		{"white", style.RGB(255, 255, 255)},
		{"rgb(10, 20, 30)", style.RGB(10, 20, 30)},
		{"rgba(10, 20, 30, 0.5)", style.RGBA(10, 20, 30, 0.5)},
		{"rgb(10 20 30 / 50%)", style.RGBA(10, 20, 30, 0.5)},
		{"hsl(0, 100%, 50%)", style.RGB(255, 0, 0)},
		{"hsla(120, 100%, 50%, 0.5)", style.RGBA(0, 255, 0, 0.5)},
		{"hsl(240 100% 50% / 1)", style.RGB(0, 0, 255)},
	}
	for _, tc := range tests {
		got, err := Parse(tc.in)
		if err != nil {
			t.Fatalf("Parse(%q) error: %v", tc.in, err)
		}
		gs, ws := got.SRGB(), tc.want.SRGB()
		if gs != ws {
			t.Errorf("Parse(%q) = %+v, want %+v", tc.in, gs, ws)
		}
	}

	oklch, err := Parse("oklch(0.7 0.2 150 / 0.8)")
	if err != nil {
		t.Fatalf("Parse oklch error: %v", err)
	}
	if !oklch.IsSet() {
		t.Fatal("expected oklch color to be set")
	}

	p3, err := Parse("color(display-p3 1 0.2 0.1 / 0.9)")
	if err != nil {
		t.Fatalf("Parse display-p3 error: %v", err)
	}
	if !p3.IsWide() {
		t.Fatal("expected display-p3 color to be wide gamut")
	}

	if _, err := Parse("not-a-color"); err == nil {
		t.Fatal("expected error for invalid color")
	}
}
