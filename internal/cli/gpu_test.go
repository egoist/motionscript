package cli

import (
	"errors"
	"testing"
)

func TestGPUFailed(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("vulkan: vkCreateInstance failed (incompatible driver)"), true},
		{errors.New("vulkan: no GPU"), true},
		{errors.New("vulkan: no libvulkan.so.1"), true},
		{errors.New("metal: no device"), true},
		{errors.New("d3d11: cannot create the device"), true},
		{errors.New("render: no GPU renderer on this system"), true},
		{errors.New("render: no GStreamer: install it, or encode with Options{Encoder: render.FFmpeg}"), false},
		{errors.New("render: H264 goes into WebM alone"), false},
		{errors.New("ReferenceError: foo is not defined"), false},
		{errors.New("compile: unexpected token"), false},
	} {
		if got := gpuFailed(tc.err); got != tc.want {
			t.Errorf("gpuFailed(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
