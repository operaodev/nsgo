package gputest

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	barrierGroups      = 5
	barrierInvocations = 64
)

// barrierWGSL sums each workgroup's 64 numbers in workgroup memory. inlined waits at its barriers itself; the entry points after it leave that to helpers.
const barrierWGSL = `
struct Params {
	first: u32,
}

@group(0) @binding(0) var<storage, read> input: array<u32>;
@group(0) @binding(1) var<storage, read_write> out: array<u32>;
@group(0) @binding(2) var<storage, read_write> turn: array<u32>;
@group(0) @binding(3) var<uniform> params: Params;

var<workgroup> scratch: array<u32, 64>;
var<private> steps: u32;

@compute @workgroup_size(64)
fn inlined(@builtin(local_invocation_index) lid: u32, @builtin(workgroup_id) wg: vec3<u32>) {
	scratch[lid] = input[wg.x * 64u + lid];
	workgroupBarrier();
	var stride = 32u;
	loop {
		if stride == 0u { break; }
		if lid < stride { scratch[lid] = scratch[lid] + scratch[lid + stride]; }
		workgroupBarrier();
		stride = stride / 2u;
	}
	if lid == 0u { out[wg.x] = scratch[0]; }
}

@compute @workgroup_size(64)
fn direct(@builtin(local_invocation_index) lid: u32, @builtin(workgroup_id) wg: vec3<u32>) {
	scratch[lid] = input[wg.x * 64u + lid];
	workgroupBarrier();
	reduce(lid);
	if lid == 0u { out[wg.x] = scratch[0]; }
}

@compute @workgroup_size(64)
fn nested(@builtin(local_invocation_index) lid: u32, @builtin(workgroup_id) wg: vec3<u32>) {
	load(lid, wg.x);
	let sum = total(lid);
	if lid == 0u { out[wg.x] = sum; }
}

// selected chooses a helper's value for one invocation, though all must wait in it: select evaluates both its values, unlike the ?: that MSL and GLSL write it as.
@compute @workgroup_size(64)
fn selected(@builtin(local_invocation_index) lid: u32, @builtin(workgroup_id) wg: vec3<u32>) {
	load(lid, wg.x);
	let sum = select(0u, total(lid), lid == 0u);
	if lid == 0u { out[wg.x] = sum; }
}

// operand uses helpers' values within an expression, whose earlier operand reads what they overwrite.
@compute @workgroup_size(64)
fn operand(@builtin(local_invocation_index) lid: u32, @builtin(workgroup_id) wg: vec3<u32>) {
	load(lid, wg.x);
	let mixed = i32(scratch[lid]) * 1000 + i32(total(lid)) % 1000 + signed_total(lid) % 1000;
	if lid == 0u { out[wg.x] = u32(mixed); }
}

// early returns from a helper before its barrier when params.first is 0, and otherwise counts its steps through a pointer and a private variable.
@compute @workgroup_size(64)
fn early(@builtin(local_invocation_index) lid: u32, @builtin(workgroup_id) wg: vec3<u32>) {
	load(lid, wg.x);
	var count = 0u;
	let sum = counted(lid, params.first, &count);
	if lid == 0u { out[wg.x] = sum * 100u + count * 10u + steps; }
}

// exchanged reads its neighbour's number from a storage buffer after a helper's storageBarrier.
@compute @workgroup_size(64)
fn exchanged(@builtin(local_invocation_index) lid: u32, @builtin(workgroup_id) wg: vec3<u32>) {
	publish(wg.x * 64u + lid);
	scratch[lid] = turn[wg.x * 64u + (lid + 1u) % 64u] * (lid + 1u);
	workgroupBarrier();
	reduce(lid);
	if lid == 0u { out[wg.x] = scratch[0]; }
}

fn load(lid: u32, wg: u32) {
	scratch[lid] = input[wg * 64u + lid];
	workgroupBarrier();
}

fn publish(at: u32) {
	turn[at] = input[at];
	storageBarrier();
}

fn total(lid: u32) -> u32 {
	reduce(lid);
	return scratch[0];
}

fn signed_total(lid: u32) -> i32 {
	return i32(total(lid));
}

fn reduce(lid: u32) {
	var stride = 32u;
	loop {
		if stride == 0u { break; }
		if lid < stride { scratch[lid] = scratch[lid] + scratch[lid + stride]; }
		workgroupBarrier();
		stride = stride / 2u;
	}
}

fn counted(lid: u32, first: u32, count: ptr<function, u32>) -> u32 {
	if first == 0u { return 7u; }
	for (var stride = first; stride > 0u; stride = stride / 2u) {
		if lid < stride { scratch[lid] = scratch[lid] + scratch[lid + stride]; }
		*count += 1u;
		if stride == 32u { workgroupBarrier(); continue; }
		steps += 1u;
		workgroupBarrier();
	}
	return scratch[0];
}
`

// CheckBarrierHelpers runs reductions whose barriers are in helper functions on r, which runs compute, and holds each workgroup's result to the one the CPU works out, as it holds the same reduction written in the entry point (#5453).
func CheckBarrierHelpers(t *testing.T, r Renderer) {
	t.Helper()
	dev := r.Device()
	values := make([]uint32, barrierGroups*barrierInvocations)
	for i := range values {
		values[i] = uint32(i*7919) % 1000
	}
	buffer := func(usage gpu.BufferUsage, vals []uint32) *gpu.Buffer { return wordBuffer(t, dev, usage, vals) }
	module := gpu.MustCompileWGSL(barrierWGSL)
	layout, err := dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingTypeReadOnlyStorageBuffer},
		{Binding: 1, Visibility: gpu.StageCompute, Type: gpu.BindingTypeStorageBuffer},
		{Binding: 2, Visibility: gpu.StageCompute, Type: gpu.BindingTypeStorageBuffer},
		{Binding: 3, Visibility: gpu.StageCompute, Type: gpu.BindingUniform},
	})
	if err != nil {
		t.Fatalf("CreateBindGroupLayout: %v", err)
	}
	input := buffer(gpu.UsageStorage, values)
	turn := buffer(gpu.UsageStorage, make([]uint32, len(values)))

	sum := func(group []uint32) uint32 {
		var s uint32
		for _, v := range group {
			s += v
		}
		return s
	}
	// reduced is what a second reduction of a group already reduced gives, as each number below 32 holds a partial sum by then.
	reduced := func(group []uint32) uint32 {
		s := append([]uint32(nil), group...)
		for range 2 {
			for stride := barrierInvocations / 2; stride > 0; stride /= 2 {
				for i := range stride {
					s[i] += s[i+stride]
				}
			}
		}
		return s[0]
	}
	for _, tc := range []struct {
		name, entry string
		first       uint32
		want        func(group []uint32) uint32
	}{
		{"inlined", "inlined", 0, sum},
		{"direct", "direct", 0, sum},
		{"nested", "nested", 0, sum},
		{"selected", "selected", 0, sum},
		{"operand", "operand", 0, func(group []uint32) uint32 { return group[0]*1000 + sum(group)%1000 + reduced(group)%1000 }},
		{"early return", "early", 0, func([]uint32) uint32 { return 700 }},
		{"no early return", "early", 32, func(group []uint32) uint32 { return sum(group)*100 + 65 }},
		{"exchanged", "exchanged", 0, func(group []uint32) uint32 {
			var s uint32
			for i := range group {
				s += group[(i+1)%len(group)] * uint32(i+1)
			}
			return s
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := buffer(gpu.UsageStorage|gpu.UsageCopySrc, []uint32{math.MaxUint32, math.MaxUint32, math.MaxUint32, math.MaxUint32, math.MaxUint32})
			group, err := dev.CreateBindGroup(nil, layout, []gpu.BindGroupEntry{
				{Binding: 0, Buffer: input}, {Binding: 1, Buffer: out}, {Binding: 2, Buffer: turn},
				{Binding: 3, Buffer: buffer(gpu.UsageUniform, []uint32{tc.first, 0, 0, 0})},
			})
			if err != nil {
				t.Fatalf("CreateBindGroup: %v", err)
			}
			sums := runCompute(t, r, module, tc.entry, layout, group, out, barrierGroups, barrierGroups)
			for g := range barrierGroups {
				if want := tc.want(values[g*barrierInvocations : (g+1)*barrierInvocations]); sums[g] != want {
					t.Errorf("workgroup %d = %d, want %d", g, sums[g], want)
				}
			}
		})
	}
	t.Logf("ran on %s (%s)", dev.Adapter().API, dev.Adapter().Description)
}
