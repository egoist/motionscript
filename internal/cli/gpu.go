package cli

import (
	"fmt"
	"os"
	"strings"
)

// gpuFailed reports whether err came out of the GPU renderer, as
// opposed to the composition or the encoder. mygo's render package
// exports no sentinel for a GPU that cannot start, but its backends
// name themselves in every error they return — "vulkan: ", "metal: ",
// "d3d11: " — and neither composition nor encoder errors carry those
// prefixes. A platform with no GPU backend at all fails in render
// itself, with "render: no GPU renderer on this system".
func gpuFailed(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	if msg == "render: no GPU renderer on this system" {
		return true
	}
	for _, backend := range []string{"vulkan: ", "metal: ", "d3d11: "} {
		if strings.HasPrefix(msg, backend) {
			return true
		}
	}
	return false
}

// warnGPUFallback tells the user the GPU renderer is unavailable and
// that rendering continues on the CPU instead.
func warnGPUFallback(err error) {
	fmt.Fprintf(os.Stderr, "warning: GPU renderer unavailable (%v), falling back to CPU\n", err)
}
