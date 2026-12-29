package gputest

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"
)

const effectWords = 8

// effectWGSL calls helpers that write memory within expressions, and leaves in out what the expressions gave and what the helpers wrote. Every buffer starts zeroed.
const effectWGSL = `
@group(0) @binding(0) var<storage, read_write> out: array<u32, 8>;
@group(0) @binding(1) var<storage, read_write> n: array<u32, 8>;
@group(0) @binding(2) var<storage, read_write> hits: atomic<u32>;

var<private> seen: u32;
var<workgroup> shared_count: u32;

// bump adds by to n[0] and returns what that gives.
fn bump(by: u32) -> u32 {
	n[0] += by;
	return n[0];
}

// through writes only by what it calls, which is declared after it.
fn through(by: u32) -> u32 { return deeper(by); }
fn deeper(by: u32) -> u32 { return bump(by) + 0u; }

// passes counts a call and returns whether at most limit were made.
fn passes(limit: u32) -> bool { return bump(1u) <= limit; }

fn bit(b: bool) -> u32 { return select(0u, 1u, b); }

fn see() -> u32 {
	seen += 1u;
	return seen;
}

fn share() -> u32 {
	shared_count += 1u;
	return shared_count;
}

fn hit() -> u32 { return atomicAdd(&hits, 1u) + 1u; }

fn pair(a: u32, b: u32) -> u32 { return a * 10u + b; }

fn keep(at: ptr<function, u32>) -> u32 {
	*at += 1u;
	return *at;
}

@compute @workgroup_size(1)
fn selects(@builtin(workgroup_id) id: vec3<u32>) {
	let no = id.x == 1u;
	out[0] = select(50u, bump(1u), no);
	out[1] = select(bump(1u), 70u, !no);
	out[2] = n[0];
	out[3] = select(40u, through(1u), no) + n[0];
	let v = select(vec2<u32>(bump(1u), 5u), vec2<u32>(6u, bump(1u)), vec2<bool>(no, !no));
	out[4] = v.x * 10u + v.y;
	out[5] = select(select(1u, bump(1u), no), bump(1u), no) + n[0] * 10u;
	out[6] = select(0u, see(), no) + select(0u, share(), no) + select(0u, hit(), no) + seen * 100u + shared_count * 10u;
	out[7] = atomicLoad(&hits);
}

@compute @workgroup_size(1)
fn logic(@builtin(workgroup_id) id: vec3<u32>) {
	let yes = id.x == 0u;
	let no = !yes;
	var r = 0u;
	if no && passes(9u) { r += 1u; }
	if yes || passes(9u) { r += 2u; }
	out[0] = n[0] * 10u + r;
	if yes && passes(9u) { r += 4u; }
	if no || passes(9u) { r += 8u; }
	out[1] = n[0] * 100u + r;
	let a = (no && passes(9u)) || (yes && passes(2u));
	out[2] = n[0] * 10u + bit(a);
	let b = passes(0u) && passes(9u);
	out[3] = n[0] * 10u + bit(b);
	let c = passes(9u) || passes(9u);
	out[4] = n[0] * 10u + bit(c);
	out[5] = select(1u, 2u, no && passes(9u)) + n[0] * 10u;
	let d = passes(9u) & (no && passes(9u));
	out[6] = n[0] * 10u + bit(d);
	let e = n[0] == 6u && bump(1u) == 7u && n[0] == 7u;
	out[7] = n[0] * 10u + bit(e);
}

@compute @workgroup_size(1)
fn loops(@builtin(workgroup_id) id: vec3<u32>) {
	var turns = 0u;
	while passes(3u) { turns += 1u; }
	out[0] = n[0] * 10u + turns;
	n[0] = 0u;
	turns = 0u;
	for (var i = 0u; i < 3u && passes(9u); i++) { turns += 1u; }
	out[1] = n[0] * 10u + turns;
	n[0] = 0u;
	turns = 0u;
	for (var i = 0u; i < 9u && passes(2u); i++) {
		if i == 0u { continue; }
		turns += 1u;
	}
	out[2] = n[0] * 10u + turns;
	n[0] = 0u;
	turns = 0u;
	loop {
		turns += 1u;
		continuing { break if turns > 1u && !passes(2u); }
	}
	out[3] = n[0] * 10u + turns;
	n[0] = 0u;
	turns = 0u;
	for (var i = bump(1u); i < 4u; i += bump(1u)) { turns += 1u; }
	out[4] = n[0] * 10u + turns;
	n[0] = 0u;
	if id.x == 1u { out[5] = 1u; } else if passes(0u) { out[5] = 2u; } else if passes(2u) { out[5] = n[0] * 10u + 3u; }
	n[0] = 0u;
	switch bump(1u) + n[0] {
		case 1u: { out[6] = 1u; }
		case 2u: { out[6] = 2u + n[0] * 10u; }
		default: { out[6] = 3u; }
	}
	turns = 0u;
	while select(false, passes(4u), turns < 9u) { turns += 1u; }
	out[7] = n[0] * 10u + turns;
}

@compute @workgroup_size(1)
fn order() {
	out[0] = n[0] * 10u + bump(1u);
	out[1] = bump(1u) * 10u + n[0];
	out[2] = bump(1u) * 10u + bump(1u);
	out[3] = pair(n[0], bump(1u));
	out[4] = pair(bump(1u), n[0]) + n[0] * 100u;
	let v = vec3<u32>(n[0], through(1u), n[0]);
	out[5] = v.x * 100u + v.y * 10u + v.z;
	out[6] = seen * 100u + see() * 10u + see() + seen * 1000u;
	var k = 0u;
	out[7] = k * 100u + keep(&k) * 10u + k + bump(1u) * 1000u;
}

@compute @workgroup_size(1)
fn assigns() {
	n[0] += bump(1u);
	out[0] = n[0];
	n[0] = 1u;
	n[n[0]] = bump(1u);
	out[1] = n[1] * 10u + n[2];
	n[0] = 1u;
	n[bump(1u)] = n[0] + 5u;
	out[2] = n[2];
	n[0] = 1u;
	n[bump(1u)] += bump(1u);
	out[3] = n[2] * 10u + n[3];
	var x = 3u;
	x *= bump(1u);
	out[4] = x;
	x += keep(&x);
	out[5] = x;
	seen = 2u;
	seen -= see() - 2u;
	out[6] = seen;
	n[0] = 0u;
	_ = bump(1u);
	_ = 1u + bump(1u);
	_ = vec2<u32>(bump(1u), 0u).y;
	out[7] = n[0];
}
`

// CheckCallEffects runs helpers that write memory within expressions on r, which runs compute, and holds what they do to WGSL's rules: select evaluates both its values, && and || skip their right side where the left decides, and operands are evaluated from left to right (#6726).
func CheckCallEffects(t *testing.T, r Renderer) {
	t.Helper()
	dev := r.Device()
	module := gpu.MustCompileWGSL(effectWGSL)
	layout, err := dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingTypeStorageBuffer},
		{Binding: 1, Visibility: gpu.StageCompute, Type: gpu.BindingTypeStorageBuffer},
		{Binding: 2, Visibility: gpu.StageCompute, Type: gpu.BindingTypeStorageBuffer},
	})
	if err != nil {
		t.Fatalf("CreateBindGroupLayout: %v", err)
	}
	for _, tc := range []struct {
		entry string
		want  []uint32
	}{
		{"selects", []uint32{50, 70, 2, 43, 45, 71, 110, 1}},
		{"logic", []uint32{2, 214, 30, 40, 51, 51, 60, 71}},
		{"loops", []uint32{43, 33, 31, 34, 32, 23, 12, 53}},
		{"order", []uint32{1, 22, 34, 45, 666, 677, 2012, 8011}},
		{"assigns", []uint32{1, 20, 7, 100, 12, 25, 1, 3}},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			zero := make([]uint32, effectWords)
			out := wordBuffer(t, dev, gpu.UsageStorage|gpu.UsageCopySrc, zero)
			group, err := dev.CreateBindGroup(nil, layout, []gpu.BindGroupEntry{
				{Binding: 0, Buffer: out},
				{Binding: 1, Buffer: wordBuffer(t, dev, gpu.UsageStorage, zero)},
				{Binding: 2, Buffer: wordBuffer(t, dev, gpu.UsageStorage, zero[:1])},
			})
			if err != nil {
				t.Fatalf("CreateBindGroup: %v", err)
			}
			if got := runCompute(t, r, module, tc.entry, layout, group, out, 1, effectWords); !slices.Equal(got, tc.want) {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
	t.Logf("ran on %s (%s)", dev.Adapter().API, dev.Adapter().Description)
}
