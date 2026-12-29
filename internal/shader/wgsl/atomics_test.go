package wgsl_test

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
)

// WGSL allows atomic built-ins in every stage but the vertex one, in an entry point or in a helper it reaches (#6784).
func TestPipelineRefusesAtomicsInVertexShaders(t *testing.T) {
	const helpers = `@group(0) @binding(0) var<storage, read_write> count: atomic<u32>;
fn nested() -> u32 { return hit(); }
fn hit() -> u32 { return atomicAdd(&count, 1u); }
`
	vertex := func(body string) string {
		return "@vertex fn vs_main() -> @builtin(position) vec4<f32> { " + body + " return vec4<f32>(0.0); }\n"
	}
	const others = `@fragment fn fs_main() -> @location(0) vec4<f32> { return vec4<f32>(f32(nested())); }
@compute @workgroup_size(1) fn cs_main() { atomicStore(&count, nested()); }
`
	for call, name := range map[string]string{
		"_ = atomicLoad(&count);":                        "atomicLoad",
		"atomicStore(&count, 1u);":                       "atomicStore",
		"atomicAdd(&count, 1u);":                         "atomicAdd",
		"_ = atomicCompareExchangeWeak(&count, 0u, 1u);": "atomicCompareExchangeWeak",
	} {
		_, err := wgsl.CompilePipeline(helpers + vertex(call) + others)
		wantCompileError(t, err, 4, name+" is not allowed in a vertex shader")
	}
	_, err := wgsl.CompilePipeline(helpers + vertex("_ = nested();") + others)
	wantCompileError(t, err, 3, "atomicAdd is not allowed in a vertex shader, and @vertex vs_main reaches it through hit")

	if _, err := wgsl.CompilePipeline(helpers + vertex("") + others); err != nil {
		t.Errorf("atomics in fragment and compute shaders beside a vertex shader: %v", err)
	}
}
