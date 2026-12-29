package driver

import (
	"fmt"
	"math"
	"slices"
)

// appendCorner appends an axis-aligned elliptical arc around (cx, cy)
// between two angles in degrees to ops, as a cubic curve per quarter turn.
func appendCorner(ops []DrawOp, cx, cy, rx, ry float32, from, to float64) []DrawOp {
	a0 := from * math.Pi / 180
	a1 := to * math.Pi / 180
	n := int(math.Ceil(math.Abs(a1-a0) / (math.Pi / 2)))
	ops = slices.Grow(ops, n)
	step := (a1 - a0) / float64(n)
	for i := range n {
		t0 := a0 + float64(float64(i)*step)
		t1 := t0 + step
		alpha := 4.0 / 3.0 * math.Tan((t1-t0)/4)
		s0, c0 := math.Sincos(t0)
		s1, c1 := math.Sincos(t1)
		x0, y0 := float64(cx)+float64(float64(rx)*c0), float64(cy)+float64(float64(ry)*s0)
		x1, y1 := float64(cx)+float64(float64(rx)*c1), float64(cy)+float64(float64(ry)*s1)
		d0x, d0y := -float64(rx)*s0, float64(ry)*c0
		d1x, d1y := -float64(rx)*s1, float64(ry)*c1
		ops = append(ops, DrawOp{Kind: DrawCubicTo, X1: float32(x0 + float64(alpha*d0x)), Y1: float32(y0 + float64(alpha*d0y)),
			X2: float32(x1 - float64(alpha*d1x)), Y2: float32(y1 - float64(alpha*d1y)), X: float32(x1), Y: float32(y1)})
	}
	return ops
}

// appendPathData appends the ops of SVG path data to ops. It understands
// every command of SVG 1.1's path grammar; arcs become cubic curves.
//
// When joins is not nil, it receives the index in ops of every cubic curve that continues an arc after its first, whose start is not a vertex of the path.
func appendPathData(ops []DrawOp, d string, joins *[]int) ([]DrawOp, error) {
	sc := svgScanner{s: d}
	sc.skip()
	if sc.eof() {
		return ops, nil
	}
	if !isPathCommand(sc.peek()) {
		return ops, fmt.Errorf("svg: path data %q: expected a command", d)
	}
	rem := len(d) - sc.i
	ops = slices.Grow(ops, min(rem, rem/16+4))
	var (
		x, y   float32 // the current point
		sx, sy float32 // the subpath's start
		ctrlX  float32 // the last cubic control point
		ctrlY  float32
		quadX  float32 // the last quadratic control point
		quadY  float32
		last   byte // the command repeated by bare numbers
		prev   byte // the command of the segment before
	)
	for {
		sc.skip()
		if sc.eof() {
			return ops, nil
		}
		var cmd byte
		if b := sc.peek(); isPathCommand(b) {
			cmd = sc.next()
		} else if last != 0 {
			cmd = last
		} else {
			return ops, fmt.Errorf("svg: path data %q: expected a command", d)
		}
		lower := cmd >= 'a' && cmd <= 'z'
		switch cmd {
		case 'M', 'm':
			nx, ok := sc.number()
			if !ok {
				goto badNum
			}
			ny, ok := sc.number()
			if !ok {
				goto badNum
			}
			if lower {
				x, y = x+nx, y+ny
			} else {
				x, y = nx, ny
			}
			sx, sy = x, y
			ops = append(ops, DrawOp{Kind: DrawMoveTo, X: x, Y: y})
			prev = 'M'
			last = 'L'
			if lower {
				last = 'l'
			}
			for sc.numberStart() {
				nx, ok := sc.number()
				if !ok {
					goto badNum
				}
				ny, ok := sc.number()
				if !ok {
					goto badNum
				}
				if lower {
					x, y = x+nx, y+ny
				} else {
					x, y = nx, ny
				}
				ops = append(ops, DrawOp{Kind: DrawLineTo, X: x, Y: y})
				prev = 'L'
			}
		case 'L', 'l':
			if !sc.numberStart() {
				return ops, fmt.Errorf("svg: path data %q: L needs a point", d)
			}
			for sc.numberStart() {
				nx, ok := sc.number()
				if !ok {
					goto badNum
				}
				ny, ok := sc.number()
				if !ok {
					goto badNum
				}
				if lower {
					x, y = x+nx, y+ny
				} else {
					x, y = nx, ny
				}
				ops = append(ops, DrawOp{Kind: DrawLineTo, X: x, Y: y})
				prev = 'L'
			}
			last = cmd
		case 'H', 'h':
			if !sc.numberStart() {
				return ops, fmt.Errorf("svg: path data %q: H needs a number", d)
			}
			for sc.numberStart() {
				nx, ok := sc.number()
				if !ok {
					goto badNum
				}
				if lower {
					x += nx
				} else {
					x = nx
				}
				ops = append(ops, DrawOp{Kind: DrawLineTo, X: x, Y: y})
				prev = 'L'
			}
			last = cmd
		case 'V', 'v':
			if !sc.numberStart() {
				return ops, fmt.Errorf("svg: path data %q: V needs a number", d)
			}
			for sc.numberStart() {
				ny, ok := sc.number()
				if !ok {
					goto badNum
				}
				if lower {
					y += ny
				} else {
					y = ny
				}
				ops = append(ops, DrawOp{Kind: DrawLineTo, X: x, Y: y})
				prev = 'L'
			}
			last = cmd
		case 'C', 'c':
			for sc.numberStart() {
				x1, ok := sc.number()
				if !ok {
					goto badNum
				}
				y1, ok := sc.number()
				if !ok {
					goto badNum
				}
				x2, ok := sc.number()
				if !ok {
					goto badNum
				}
				y2, ok := sc.number()
				if !ok {
					goto badNum
				}
				nx, ok := sc.number()
				if !ok {
					goto badNum
				}
				ny, ok := sc.number()
				if !ok {
					goto badNum
				}
				if lower {
					x1, y1, x2, y2 = x+x1, y+y1, x+x2, y+y2
					x, y = x+nx, y+ny
				} else {
					x, y = nx, ny
				}
				ops = append(ops, DrawOp{Kind: DrawCubicTo, X1: x1, Y1: y1, X2: x2, Y2: y2, X: x, Y: y})
				ctrlX, ctrlY, prev = x2, y2, 'C'
			}
			last = cmd
		case 'S', 's':
			for sc.numberStart() {
				x2, ok := sc.number()
				if !ok {
					goto badNum
				}
				y2, ok := sc.number()
				if !ok {
					goto badNum
				}
				nx, ok := sc.number()
				if !ok {
					goto badNum
				}
				ny, ok := sc.number()
				if !ok {
					goto badNum
				}
				x1, y1 := x, y
				if prev == 'C' || prev == 'S' {
					x1, y1 = float32(2*x)-ctrlX, float32(2*y)-ctrlY
				}
				if lower {
					x2, y2 = x+x2, y+y2
					x, y = x+nx, y+ny
				} else {
					x, y = nx, ny
				}
				ops = append(ops, DrawOp{Kind: DrawCubicTo, X1: x1, Y1: y1, X2: x2, Y2: y2, X: x, Y: y})
				ctrlX, ctrlY, prev = x2, y2, 'S'
			}
			last = cmd
		case 'Q', 'q':
			for sc.numberStart() {
				qx, ok := sc.number()
				if !ok {
					goto badNum
				}
				qy, ok := sc.number()
				if !ok {
					goto badNum
				}
				nx, ok := sc.number()
				if !ok {
					goto badNum
				}
				ny, ok := sc.number()
				if !ok {
					goto badNum
				}
				if lower {
					qx, qy = x+qx, y+qy
					x, y = x+nx, y+ny
				} else {
					x, y = nx, ny
				}
				ops = append(ops, DrawOp{Kind: DrawQuadTo, X1: qx, Y1: qy, X: x, Y: y})
				quadX, quadY, prev = qx, qy, 'Q'
			}
			last = cmd
		case 'T', 't':
			for sc.numberStart() {
				nx, ok := sc.number()
				if !ok {
					goto badNum
				}
				ny, ok := sc.number()
				if !ok {
					goto badNum
				}
				qx, qy := x, y
				if prev == 'Q' || prev == 'T' {
					qx, qy = float32(2*x)-quadX, float32(2*y)-quadY
				}
				if lower {
					x, y = x+nx, y+ny
				} else {
					x, y = nx, ny
				}
				ops = append(ops, DrawOp{Kind: DrawQuadTo, X1: qx, Y1: qy, X: x, Y: y})
				quadX, quadY, prev = qx, qy, 'T'
			}
			last = cmd
		case 'A', 'a':
			for sc.numberStart() {
				rx, ok := sc.number()
				if !ok {
					goto badNum
				}
				ry, ok := sc.number()
				if !ok {
					goto badNum
				}
				rotation, ok := sc.number()
				if !ok {
					goto badNum
				}
				large, ok := sc.flag()
				if !ok {
					return ops, fmt.Errorf("svg: path data %q: expected an arc flag", d)
				}
				sweep, ok := sc.flag()
				if !ok {
					return ops, fmt.Errorf("svg: path data %q: expected an arc flag", d)
				}
				nx, ok := sc.number()
				if !ok {
					goto badNum
				}
				ny, ok := sc.number()
				if !ok {
					goto badNum
				}
				if lower {
					nx, ny = x+nx, y+ny
				}
				first := len(ops)
				ops = appendSVGArc(ops, x, y, rx, ry, rotation, large, sweep, nx, ny)
				if joins != nil {
					for i := first + 1; i < len(ops); i++ {
						*joins = append(*joins, i)
					}
				}
				x, y = nx, ny
				prev = 'A'
			}
			last = cmd
		case 'Z', 'z':
			ops = append(ops, DrawOp{Kind: DrawClosePath})
			x, y = sx, sy
			prev = 'Z'
			last = 0
		default:
			return ops, fmt.Errorf("svg: path data %q: unknown command %q", d, cmd)
		}
	}
badNum:
	return ops, fmt.Errorf("svg: path data %q: expected a number", d)
}

// appendSVGArc appends an SVG elliptical arc from (x0, y0) to (x1, y1) as
// cubic curves, following SVG 1.1's endpoint to center conversion (F.6.5).
func appendSVGArc(ops []DrawOp, x0, y0, rx, ry, rotation float32, large, sweep bool, x1, y1 float32) []DrawOp {
	if rx == 0 || ry == 0 {
		return append(ops, DrawOp{Kind: DrawLineTo, X: x1, Y: y1})
	}
	if x0 == x1 && y0 == y1 {
		return ops
	}
	rx, ry = float32(math.Abs(float64(rx))), float32(math.Abs(float64(ry)))
	phi := float64(rotation) * math.Pi / 180
	sin, cos := math.Sincos(phi)
	frx, fry := float64(rx), float64(ry)
	dx, dy := (float64(x0)-float64(x1))/2, (float64(y0)-float64(y1))/2
	xp := float64(cos*dx) + float64(sin*dy)
	yp := float64(-sin*dx) + float64(cos*dy)
	lambda := xp*xp/(frx*frx) + yp*yp/(fry*fry)
	if lambda > 1 {
		s := math.Sqrt(lambda)
		frx, fry = frx*s, fry*s
	}
	num := float64(frx*frx*fry*fry) - float64(frx*frx*yp*yp) - float64(fry*fry*xp*xp)
	den := float64(frx*frx*yp*yp) + float64(fry*fry*xp*xp)
	coef := 0.0
	// Radii scaled up to reach leave one center, halfway: num is then only rounding error, which the root would magnify and the count of segments below would show.
	if lambda <= 1 && num > 0 && den > 0 {
		coef = math.Sqrt(num / den)
	}
	if large == sweep {
		coef = -coef
	}
	cxp := coef * frx * yp / fry
	cyp := -coef * fry * xp / frx
	cx := float64(cos*cxp) - float64(sin*cyp) + float64((float64(x0)+float64(x1))/2)
	cy := float64(sin*cxp) + float64(cos*cyp) + float64((float64(y0)+float64(y1))/2)
	ux, uy := (xp-cxp)/frx, (yp-cyp)/fry
	vx, vy := (-xp-cxp)/frx, (-yp-cyp)/fry
	a0 := math.Atan2(uy, ux)
	da := math.Atan2(float64(ux*vy)-float64(uy*vx), float64(ux*vx)+float64(uy*vy))
	if !sweep && da > 0 {
		da -= 2 * math.Pi
	}
	if sweep && da < 0 {
		da += 2 * math.Pi
	}
	// A last bit that differs between architectures must not make a quarter turn two segments.
	segments := max(int(math.Ceil(math.Abs(da)/(math.Pi/2)-1e-6)), 1)
	step := da / float64(segments)
	ops = slices.Grow(ops, segments)
	at := func(t float64) (x, y, dx, dy float64) {
		st, ct := math.Sincos(t)
		x = cx + float64(frx*ct*cos) - float64(fry*st*sin)
		y = cy + float64(frx*ct*sin) + float64(fry*st*cos)
		dx = float64(-frx*st*cos) - float64(fry*ct*sin)
		dy = float64(-frx*st*sin) + float64(fry*ct*cos)
		return
	}
	for i := range segments {
		t0 := a0 + float64(float64(i)*step)
		t1 := t0 + step
		alpha := 4.0 / 3.0 * math.Tan((t1-t0)/4)
		sx, sy, d0x, d0y := at(t0)
		ex, ey, d1x, d1y := at(t1)
		ops = append(ops, DrawOp{Kind: DrawCubicTo,
			X1: float32(sx + float64(alpha*d0x)), Y1: float32(sy + float64(alpha*d0y)),
			X2: float32(ex - float64(alpha*d1x)), Y2: float32(ey - float64(alpha*d1y)),
			X: float32(ex), Y: float32(ey)})
	}
	return ops
}

func isPathCommand(b byte) bool {
	switch b {
	case 'M', 'm', 'L', 'l', 'H', 'h', 'V', 'v', 'C', 'c', 'S', 's',
		'Q', 'q', 'T', 't', 'A', 'a', 'Z', 'z':
		return true
	}
	return false
}
