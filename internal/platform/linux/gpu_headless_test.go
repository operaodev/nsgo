//go:build linux && !android

package linux

import (
	"errors"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/platform/gputest"
)

// TestHeadlessGLKeepsTheTopRowFirst holds OpenGL and OpenGL ES, which glgpu runs for headless devices and views alike, to the software device's orientation (#5488).
func TestHeadlessGLKeepsTheTopRowFirst(t *testing.T) {
	for name, forceES := range map[string]bool{"opengl": false, "opengles": true} {
		t.Run(name, func(t *testing.T) {
			gputest.CheckOrientation(t, newTestGLRenderer(t, gputest.Width, gputest.Height, forceES))
		})
	}
}

// TestHeadlessGLDrawsToOneLevelAndLayer holds OpenGL and OpenGL ES to the software device in passes that draw to, resolve into or depth test with textures of several levels, layers and slices (#5323).
func TestHeadlessGLDrawsToOneLevelAndLayer(t *testing.T) {
	for name, forceES := range map[string]bool{"opengl": false, "opengles": true} {
		t.Run(name, func(t *testing.T) {
			gputest.CheckAttachments(t, newTestGLRenderer(t, gputest.Width, gputest.Height, forceES))
		})
	}
}

// TestHeadlessGLKeepsTheChannelOrder holds OpenGL and OpenGL ES to one order of red and blue in every upload, copy and readback (#5325).
func TestHeadlessGLKeepsTheChannelOrder(t *testing.T) {
	for name, forceES := range map[string]bool{"opengl": false, "opengles": true} {
		t.Run(name, func(t *testing.T) {
			gputest.CheckChannelOrder(t, newTestGLRenderer(t, 1, 1, forceES))
		})
	}
}

// TestEGLLibrariesLoad holds the checks that keep libepoxy from aborting the process on a host with libepoxy but no libEGL, or no library for the API a headless context would use (#3659).
func TestEGLLibrariesLoad(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		present              []string
		egl, desktopGL, gles bool
	}{
		{"nothing", nil, false, false, false},
		{"no libEGL", []string{"libGL.so.1", "libOpenGL.so.0", "libGLESv2.so.2"}, false, true, true},
		{"EGL alone", []string{"libEGL.so.1"}, true, false, false},
		{"libGL", []string{"libEGL.so.1", "libGL.so.1"}, true, true, false},
		{"libOpenGL", []string{"libEGL.so.1", "libOpenGL.so.0"}, true, true, false},
		{"GLES only", []string{"libEGL.so.1", "libGLESv2.so.2"}, true, false, true},
		{"all", []string{"libEGL.so.1", "libGL.so.1", "libGLESv2.so.2"}, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			open := func(name string, _ int) (uintptr, error) {
				if slices.Contains(tc.present, name) {
					return 1, nil
				}
				return 0, errors.New(name + ": cannot open shared object file")
			}
			if got := eglLibraryLoads(open); got != tc.egl {
				t.Errorf("eglLibraryLoads(%v) = %v, want %v", tc.present, got, tc.egl)
			}
			if desktopGL, gles := glLibrariesLoad(open); desktopGL != tc.desktopGL || gles != tc.gles {
				t.Errorf("glLibrariesLoad(%v) = %v, %v, want %v, %v", tc.present, desktopGL, gles, tc.desktopGL, tc.gles)
			}
		})
	}
}

// TestHeadlessGLCopiesEveryLayer holds OpenGL and OpenGL ES to copying every layer, face and slice asked for (#6699).
func TestHeadlessGLCopiesEveryLayer(t *testing.T) {
	for name, forceES := range map[string]bool{"opengl": false, "opengles": true} {
		t.Run(name, func(t *testing.T) {
			gputest.CheckCopies(t, newTestGLRenderer(t, 1, 1, forceES))
		})
	}
}
