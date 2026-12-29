package testhost

import (
	"fmt"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// GPUSurfaceSamplesWGSL draws SurfaceSamplesFrame's two triangles: red left of a slanted edge, and blue behind it over the whole surface.
const GPUSurfaceSamplesWGSL = `
struct VSOut {
	@builtin(position) pos: vec4<f32>,
	@location(0) @interpolate(flat) color: vec4<f32>,
}

@vertex
fn vs_main(@builtin(vertex_index) index: u32) -> VSOut {
	let i = index % 3u;
	let up = f32(i & 1u);
	let away = f32(i >> 1u);
	var out: VSOut;
	if index < 3u {
		out.pos = vec4<f32>(mix(2.4 * up - 1.1, -9.0, away), mix(6.0 * up - 3.0, 0.0, away), 0.25, 1.0);
		out.color = vec4<f32>(1.0, 0.0, 0.0, 1.0);
	} else {
		out.pos = vec4<f32>(up * 4.0 - 1.0, away * 4.0 - 1.0, 0.5, 1.0);
		out.color = vec4<f32>(0.0, 0.0, 1.0, 1.0);
	}
	return out;
}

@fragment
fn fs_main(in: VSOut) -> @location(0) vec4<f32> {
	return in.color;
}
`

// SurfaceSamplesPipeline returns the op that makes SurfaceSamplesFrame's pipeline, 1, of samples samples for a surface of format with a Depth24Plus buffer.
func SurfaceSamplesPipeline(shader driver.GPUShaderStage, format driver.GPUTextureFormat, samples int) driver.GPUResourceOp {
	vertex, fragment := shader, shader
	vertex.EntryPoint, fragment.EntryPoint = "vs_main", "fs_main"
	return driver.GPUResourceOp{Kind: driver.GPUOpCreatePipeline, ID: 1, Pipeline: &driver.GPUPipelineDesc{
		Vertex: vertex, Fragment: fragment,
		DepthStencil: &driver.GPUDepthStencilState{Format: driver.GPUFormatDepth24Plus, DepthWrite: true, DepthCompare: driver.GPUCompareLess},
		Targets:      []driver.GPUColorTargetState{{Format: format}},
		SampleCount:  samples,
	}}
}

// SurfaceSamplesFrame draws red left of a slanted edge into the surface and, in a second pass that keeps its color and depth, blue behind it, and reads the surface back. The device holds SurfaceSamplesPipeline.
func SurfaceSamplesFrame(generation uint32) driver.GPUFrame {
	pass := func(firstVertex uint32, load driver.GPULoadOp) driver.GPUPass {
		return driver.GPUPass{
			ColorAttachments: []driver.GPUColorAttachment{{LoadOp: load, StoreOp: driver.GPUStoreStore, ClearColor: driver.RGB(0)}},
			DepthStencil:     &driver.GPUDepthStencilAttachment{DepthLoadOp: load, DepthStoreOp: driver.GPUStoreStore, ClearDepth: 1},
			Commands:         []driver.GPUCommand{{Kind: driver.GPUCmdSetPipeline, ID: 1}, {Kind: driver.GPUCmdDraw, U0: 3, U1: firstVertex}},
		}
	}
	return driver.GPUFrame{
		Generation: generation,
		Passes:     []driver.GPUPass{pass(0, driver.GPULoadClear), pass(3, driver.GPULoadLoad)},
		Ops:        []driver.GPUResourceOp{{Kind: driver.GPUOpReadTexture, ReadbackID: 1, ReadbackSurface: true}},
		Present:    true,
	}
}

// CheckSurfaceSamples reports whether pixels, the RGBA rows of width pixels SurfaceSamplesFrame read back, were drawn with samples samples: with 4 the edge mixes red and blue, and with 1 every pixel is one of them.
func CheckSurfaceSamples(pixels []byte, width, samples int) error {
	var red, blue, mixed int
	for i := 0; i+3 < len(pixels); i += 4 {
		r, g, b := int(pixels[i]), pixels[i+1], int(pixels[i+2])
		switch {
		case r == 255 && g == 0 && b == 0:
			red++
		case r == 0 && g == 0 && b == 255:
			blue++
		case g == 0 && r+b >= 250 && r+b <= 260:
			mixed++
		default:
			return fmt.Errorf("pixel %d, %d is %v, neither red, blue nor a mix", i/4%width, i/4/width, pixels[i:i+4])
		}
	}
	if red == 0 || blue == 0 || (mixed > 0) != (samples == 4) {
		return fmt.Errorf("%d red, %d blue and %d mixed pixels of %d samples", red, blue, mixed, samples)
	}
	return nil
}
