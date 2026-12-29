package gputest

import (
	"encoding/binary"
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"
)

// wordBuffer returns a buffer that holds vals.
func wordBuffer(t *testing.T, dev *gpu.Device, usage gpu.BufferUsage, vals []uint32) *gpu.Buffer {
	t.Helper()
	data := make([]byte, 4*len(vals))
	for i, v := range vals {
		binary.LittleEndian.PutUint32(data[4*i:], v)
	}
	b, err := dev.CreateBuffer(nil, gpu.BufferDesc{Usage: usage, Data: data})
	if err != nil {
		t.Fatalf("CreateBuffer: %v", err)
	}
	return b
}

// runCompute dispatches groups workgroups of module's entry on r with group bound, and returns the first n words it leaves in out.
func runCompute(t *testing.T, r Renderer, module *gpu.ShaderModule, entry string, layout *gpu.BindGroupLayout, group *gpu.BindGroup, out *gpu.Buffer, groups, n int) []uint32 {
	t.Helper()
	dev := r.Device()
	pipe, err := dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
		Compute: gpu.ShaderStage{Module: module, EntryPoint: entry},
		Layouts: []*gpu.BindGroupLayout{layout},
	})
	if err != nil {
		t.Fatalf("CreateComputePipeline: %v", err)
	}
	enc := dev.BeginEncoder()
	pass := enc.BeginComputePass()
	pass.SetPipeline(pipe)
	pass.SetBindGroup(0, group)
	if err := pass.Dispatch(uint32(groups), 1, 1); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	pass.End()
	dev.Submit(enc.Finish())
	var raw []byte
	dev.ReadBuffer(out, 0, uint64(4*n), func(data []byte, e error) { raw, err = data, e })
	r.WaitIdle()
	if err != nil {
		t.Fatalf("ReadBuffer: %v", err)
	}
	if err := r.LastError(); err != nil {
		t.Fatalf("device error: %v", err)
	}
	if len(raw) != 4*n {
		t.Fatalf("read %d bytes, want %d", len(raw), 4*n)
	}
	words := make([]uint32, n)
	for i := range words {
		words[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	return words
}
