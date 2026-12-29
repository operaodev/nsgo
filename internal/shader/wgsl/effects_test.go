package wgsl_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/shader/wgsl"
	"github.com/nsgo-dev/nsgo/internal/shaderir/glsl"
	"github.com/nsgo-dev/nsgo/internal/shaderir/hlsl"
	"github.com/nsgo-dev/nsgo/internal/shaderir/msl"
	irwgsl "github.com/nsgo-dev/nsgo/internal/shaderir/wgsl"
)

// effectHelpers has helpers that write memory: a storage buffer, workgroup and private memory, an atomic, and a storage buffer through a function declared after its caller.
const effectHelpers = `@group(0) @binding(0) var<storage, read_write> data: array<u32>;
@group(0) @binding(1) var<storage, read_write> count: atomic<u32>;
var<private> seen: u32;
var<workgroup> tally: u32;
fn far(x: u32) -> u32 { return store(x); }
fn store(x: u32) -> u32 { data[1] = x; return x; }
fn see(x: u32) -> u32 { seen += x; return seen; }
fn tell(x: u32) -> u32 { tally++; return x; }
fn hit(x: u32) -> u32 { return atomicAdd(&count, x); }
fn pure(x: u32) -> u32 { var y = x; y += 1u; return y; }
`

// effectWriters compiles body as a compute entry point after effectHelpers and returns it in each language without a guaranteed order of evaluation, from the entry point on.
func effectWriters(t *testing.T, body string) map[string]string {
	t.Helper()
	prog, err := wgsl.CompilePipeline(effectHelpers + "@compute @workgroup_size(1) fn main(@builtin(workgroup_id) id: vec3<u32>) {\n\tlet no = id.x == 1u;\n\t" + body + "\n}\n")
	if err != nil {
		t.Fatalf("CompilePipeline: %v", err)
	}
	m, err := msl.CompilePipeline(prog.IR)
	if err != nil {
		t.Fatalf("msl: %v", err)
	}
	h, err := hlsl.CompilePipeline(prog.IR)
	if err != nil {
		t.Fatalf("hlsl: %v", err)
	}
	g, err := glsl.CompilePipeline(prog.IR, glsl.GLSLVersion430)
	if err != nil {
		t.Fatalf("glsl: %v", err)
	}
	w, err := irwgsl.CompilePipeline(prog.IR)
	if err != nil {
		t.Fatalf("wgsl: %v", err)
	}
	if _, err := wgsl.CompilePipeline(w); err != nil {
		t.Errorf("the WGSL written does not compile: %v\n%s", err, w)
	}
	out := map[string]string{}
	for lang, src := range map[string]struct{ src, entry string }{
		"MSL": {m.Source, "kernel void"}, "HLSL": {h.ComputeSource, "[numthreads"}, "GLSL": {g.ComputeSource, "void main("},
	} {
		_, entry, ok := strings.Cut(src.src, src.entry)
		if !ok {
			t.Fatalf("%s has no %s:\n%s", lang, src.entry, src.src)
		}
		out[lang] = entry
	}
	return out
}

// helperCall matches a call of one of effectHelpers, whose numbers have one digit, unlike the initializer of private variables, and lone one that is all its statement assigns.
var (
	helperCall = regexp.MustCompile(`\bF\d\(`)
	lone       = regexp.MustCompile(`^\s*\w+ = F\d\([^?&|]*\);$`)
)

// A call that writes memory is a statement of its own where the expression may skip it or read what it writes (#6726).
func TestPipelineCallsWritersInStatements(t *testing.T) {
	for _, fn := range []string{"store", "far", "see", "tell", "hit"} {
		for name, body := range map[string]string{
			"select":        "data[0] = select(5u, F(1u), no);",
			"nested select": "data[0] = select(5u, 1u + select(F(1u), 2u, no), no);",
			"select vector": "data[0] = select(vec2<u32>(F(1u), 2u), vec2<u32>(3u), vec2<bool>(no, !no)).x;",
			"and":           "if no && F(1u) == 1u { data[0] = 1u; }",
			"or":            "if no || F(1u) == 1u { data[0] = 1u; }",
			"while":         "while no && F(1u) == 1u { data[0] = 1u; }",
			"break if":      "loop { continuing { break if no || F(1u) == 1u; } }",
			"two calls":     "data[0] = F(1u) + F(2u);",
			"read before":   "data[0] = data[2] + seen + tally + F(1u);",
			"compound":      "data[0] += F(1u); seen += F(1u); tally += F(1u);",
		} {
			t.Run(fn+"/"+name, func(t *testing.T) {
				for lang, src := range effectWriters(t, strings.ReplaceAll(body, "F(", fn+"(")) {
					calls := 0
					for line := range strings.Lines(src) {
						if n := len(helperCall.FindAllString(line, -1)); n > 0 {
							calls += n
							if n > 1 || !lone.MatchString(strings.TrimRight(line, "\n")) {
								t.Errorf("%s calls a helper within an expression: %s", lang, line)
							}
						}
					}
					if want := strings.Count(body, "F("); calls != want {
						t.Errorf("%s calls helpers %d times, want %d:\n%s", lang, calls, want, src)
					}
				}
			})
		}
	}
}

// && and || run the statements their right side needs only where WGSL evaluates it (#6726).
func TestPipelineSkipsRightSideCalls(t *testing.T) {
	guarded := regexp.MustCompile(`if \([(!]*\w+\)* \{\s*\w+ = F\d\(`)
	for _, body := range []string{
		"if no && store(1u) == 1u { data[0] = 1u; }",
		"let a = no || store(1u) == 1u; if a { data[0] = 1u; }",
		"while no && store(1u) == 1u { data[0] = 1u; }",
		"for (; no && store(1u) == 1u;) { data[0] = 1u; }",
		"data[0] = select(1u, 2u, no && store(1u) == 1u);",
		"loop { continuing { break if no && far(1u) == 1u; } }",
	} {
		for lang, src := range effectWriters(t, body) {
			if !guarded.MatchString(src) {
				t.Errorf("%s: %s calls the helper outside its condition:\n%s", body, lang, src)
			}
		}
	}
}

// A call stays in its expression when nothing there can skip it or see what it writes, as does one that writes nothing (#6726).
func TestPipelineKeepsCallsInExpressions(t *testing.T) {
	for _, body := range []string{
		"data[0] = store(1u);",
		"data[0] = store(data[2]);",
		"data[0] = store(1u) + 2u * id.x;",
		"data[0] = vec2<u32>(id.x, far(1u)).y;",
		"data[0] = select(5u, pure(1u), no);",
		"data[0] = data[2] + pure(1u);",
	} {
		for lang, src := range effectWriters(t, body) {
			if !regexp.MustCompile(`(\] = |\.Store\()[^\n]*\bF\d\(`).MatchString(src) {
				t.Errorf("%s: %s calls the helper in another statement:\n%s", body, lang, src)
			}
		}
	}
	// The phony assignment drops its value, never the call.
	for _, body := range []string{"_ = store(1u);", "_ = 1u + store(1u);", "_ = vec2<u32>(store(1u), 0u).x;", "_ = vec2<u32>(store(1u), 0u);"} {
		for lang, src := range effectWriters(t, body) {
			if n := len(helperCall.FindAllString(src, -1)); n != 1 {
				t.Errorf("%s: %s calls the helper %d times, want 1:\n%s", body, lang, n, src)
			}
		}
	}
}

// A view shader's helpers write private memory and discard, which select skips no more than a pipeline's (#6726).
func TestViewShaderCallsWritersOutsideSelect(t *testing.T) {
	for name, src := range map[string]string{
		"private": "var<private> seen: f32;\nfn see() -> f32 { seen += 0.25; return seen; }\nfn shade(uv: vec2f) -> vec4f { return vec4f(select(0.5, see(), uv.x > 0.5), seen, 0.0, 1.0); }\n",
		"order":   "var<private> seen: f32;\nfn see() -> f32 { seen += 0.25; return seen; }\nfn shade(uv: vec2f) -> vec4f { return vec4f(seen, see(), seen, 1.0); }\n",
	} {
		p, err := wgsl.Compile(src)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := msl.Fragment(p.IR, "f")
		if !regexp.MustCompile(`(?m)^\s*l\d+ = F\d+\([^?]*\bprivates\);$`).MatchString(m) {
			t.Errorf("%s: no statement calls the helper:\n%s", name, m)
		}
	}
}
