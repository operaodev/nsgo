package core

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// ---------------------------------------------------------------------------
// Reactive graph benchmarks (Signal, Memo, Selector, Batch)
// ---------------------------------------------------------------------------

func BenchmarkPerfSignalSingleSub(b *testing.B) {
	root := NewRoot(RootOptions{})
	defer root.Dispose()

	src := NewSignal(root, 0)
	var sink int
	root.renderEffect(func() {
		sink = src.Get()
	})

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		src.Set(i + 1)
	}
	_ = sink
}

func BenchmarkPerfSignalFanout250(b *testing.B) {
	root := NewRoot(RootOptions{})
	defer root.Dispose()

	src := NewSignal(root, 0)
	var sink int
	for range 250 {
		root.renderEffect(func() {
			sink += src.Get()
		})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		src.Set(i + 1)
	}
	_ = sink
}

func BenchmarkPerfSignalBatch50(b *testing.B) {
	root := NewRoot(RootOptions{})
	defer root.Dispose()

	sigs := make([]*Signal[int], 50)
	for i := range sigs {
		sigs[i] = NewSignal(root, i)
	}
	memos := make([]*Memo[int], 10)
	for i := range memos {
		base := i * 5
		memos[i] = NewMemo(root, func() int {
			return sigs[base].Get() + sigs[base+1].Get() + sigs[base+2].Get() + sigs[base+3].Get() + sigs[base+4].Get()
		})
	}
	var sink int
	for _, m := range memos {
		memo := m
		root.Effect(func() {
			sink += memo.Get()
		})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		root.Batch(func() {
			for j, s := range sigs {
				s.Set(i + j + 1)
			}
		})
	}
	_ = sink
}

func BenchmarkPerfMemoDiamondWide(b *testing.B) {
	root := NewRoot(RootOptions{})
	defer root.Dispose()

	src := NewSignal(root, 0)
	m1 := NewMemo(root, func() int { return src.Get() + 1 })
	m2 := NewMemo(root, func() int { return src.Get() * 2 })
	join := NewMemo(root, func() int { return m1.Get() + m2.Get() })

	var sink int
	for range 100 {
		root.Effect(func() {
			sink += join.Get()
		})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		src.Set(i + 1)
	}
	_ = sink
}

func BenchmarkPerfSelectorSwitch500(b *testing.B) {
	root := NewRoot(RootOptions{})
	defer root.Dispose()

	selected := NewSignal(root, 0)
	isSelected := NewSelector(root, selected.Get)
	var sink int
	for i := range 500 {
		idx := i
		root.renderEffect(func() {
			if isSelected(idx) {
				sink++
			}
		})
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		selected.Set((i + 1) % 500)
	}
	_ = sink
}

// ---------------------------------------------------------------------------
// Each / EachFunc 500-item benchmarks
// ---------------------------------------------------------------------------

func BenchmarkPerfEach500(b *testing.B) {
	const count = 500
	type item struct {
		id    int
		value int
		even  bool
	}
	full := make([]item, count)
	filtered := make([]item, 0, count/2)
	for i := range count {
		full[i] = item{id: i, value: i, even: i%2 == 0}
		if i%2 == 0 {
			filtered = append(filtered, full[i])
		}
	}

	cases := []struct {
		name string
		step func(i int, cur []item) []item
	}{
		{
			name: "steady_update",
			step: func(i int, cur []item) []item {
				next := slices.Clone(cur)
				for k := range 10 {
					idx := (i*7 + k*31) % len(next)
					next[idx].value = i*100 + k
				}
				return next
			},
		},
		{
			name: "append",
			step: func(i int, cur []item) []item {
				if len(cur) > count {
					return slices.Clone(cur[:count])
				}
				return append(slices.Clone(cur), item{id: count + 1, value: i})
			},
		},
		{
			name: "reorder",
			step: func(i int, cur []item) []item {
				next := slices.Clone(cur)
				a := i % (count - 1)
				next[a], next[count-1-a] = next[count-1-a], next[a]
				return next
			},
		},
		{
			name: "filter",
			step: func(i int, _ []item) []item {
				if i%2 == 0 {
					return filtered
				}
				return full
			},
		},
	}

	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			var list *Signal[[]item]
			tree := benchTree(b, Size{Width: 400, Height: 800}, func(cx *Scope) Node {
				list = NewSignalFunc(cx, full, nil)
				return View{Children: []Node{
					Each(list.Get, func(it item) int { return it.id },
						func(cx *Scope, it func() item, idx func() int) Node {
							return View{Style: Style{Height: Pt(20)}, Children: []Node{
								Text{ContentFunc: func() string { return fmt.Sprintf("%d:%d", idx(), it().value) }},
							}}
						}),
				}}
			})
			commitEach(b, tree, func(i int) { list.Set(tc.step(i, list.GetUntracked())) })
		})
	}
}

func BenchmarkPerfEachFunc500Steady(b *testing.B) {
	const count = 500
	type item struct {
		id    int
		label string
		tags  []string // non-plain struct requiring EachFunc equality
	}
	base := make([]item, count)
	for i := range count {
		base[i] = item{id: i, label: fmt.Sprintf("item-%d", i)}
	}
	var list *Signal[[]item]
	tree := benchTree(b, Size{Width: 400, Height: 800}, func(cx *Scope) Node {
		list = NewSignalFunc(cx, base, nil)
		return View{Children: []Node{
			EachFunc(list.Get,
				func(it item) int { return it.id },
				func(a, b item) bool { return a.id == b.id && a.label == b.label },
				func(cx *Scope, it func() item, _ func() int) Node {
					return Text{ContentFunc: func() string { return it().label }}
				}),
		}}
	})
	commitEach(b, tree, func(i int) {
		next := slices.Clone(list.GetUntracked())
		idx := i % count
		next[idx].label = fmt.Sprintf("item-%d-%d", idx, i)
		list.Set(next)
	})
}

// ---------------------------------------------------------------------------
// List key sync benchmarks (small <= 4096 and large > 4096)
// ---------------------------------------------------------------------------

func BenchmarkPerfListSyncKeys500(b *testing.B) {
	const count = 500
	type rowData struct{ key, val int }
	base := make([]rowData, count)
	for i := range count {
		base[i] = rowData{key: i, val: i}
	}
	for _, op := range []string{"prepend_drop", "swap_mid"} {
		b.Run(op, func(b *testing.B) {
			var rows *Signal[[]rowData]
			tree := benchTree(b, Size{Width: 390, Height: 844}, func(cx *Scope) Node {
				rows = NewSignalFunc(cx, base, nil)
				return List{
					Count:         func() int { return len(rows.Get()) },
					Key:           func(i int) any { return rows.Get()[i].key },
					EstimatedSize: 48,
					Style:         Style{FlexGrow: 1},
					Row: func(cx *Scope, r ListRow) Node {
						return View{Style: Style{Height: Pt(48)}, Children: []Node{
							Text{ContentFunc: func() string {
								list := rows.Get()
								idx := r.Index()
								if idx >= len(list) {
									return ""
								}
								return fmt.Sprintf("row %d", list[idx].key)
							}},
						}}
					},
				}
			})
			commitEach(b, tree, func(i int) {
				cur := rows.GetUntracked()
				if op == "prepend_drop" {
					if len(cur) > count {
						rows.Set(slices.Clone(cur[1:]))
					} else {
						next := make([]rowData, 0, len(cur)+1)
						next = append(next, rowData{key: -(i + 1), val: i})
						next = append(next, cur...)
						rows.Set(next)
					}
				} else {
					next := slices.Clone(cur)
					next[5], next[count-5] = next[count-5], next[5]
					rows.Set(next)
				}
			})
		})
	}
}

func BenchmarkPerfListSyncKeys5000(b *testing.B) {
	const count = 5000
	base := make([]int, count)
	for i := range count {
		base[i] = i
	}
	var rows *Signal[[]int]
	tree := benchTree(b, Size{Width: 390, Height: 844}, func(cx *Scope) Node {
		rows = NewSignalFunc(cx, base, nil)
		return List{
			Count:         func() int { return len(rows.Get()) },
			Key:           func(i int) any { return rows.Get()[i] },
			EstimatedSize: 48,
			Style:         Style{FlexGrow: 1},
			Row: func(cx *Scope, r ListRow) Node {
				return View{Style: Style{Height: Pt(48)}, Children: []Node{
					Text{ContentFunc: func() string {
						list := rows.Get()
						idx := r.Index()
						if idx >= len(list) {
							return ""
						}
						return fmt.Sprintf("row %d", list[idx])
					}},
				}}
			},
		}
	})
	commitEach(b, tree, func(i int) {
		cur := rows.GetUntracked()
		next := slices.Clone(cur)
		// Trigger indexedDiff probe path (swap inside live window)
		next[2], next[4] = next[4], next[2]
		rows.Set(next)
	})
}

// ---------------------------------------------------------------------------
// Tailwind parsing & resolution benchmarks
// ---------------------------------------------------------------------------

var perfTailwindSamples = []string{
	"flex flex-row items-center justify-between gap-2 px-3 py-2 rounded-md bg-white dark:bg-zinc-900 border border-zinc-200 dark:border-zinc-700",
	"text-sm font-medium text-zinc-900 dark:text-zinc-100 truncate select-none",
	"w-full h-10 px-4 py-2 rounded-lg bg-blue-600 hover:bg-blue-700 active:bg-blue-800 disabled:opacity-50 text-white font-semibold shadow-sm",
	"relative flex flex-col gap-1.5 p-4 m-2 min-w-0 max-w-md overflow-hidden rounded-xl border border-gray-300/50 bg-gray-50/80",
}

func BenchmarkPerfTailwindParseCold(b *testing.B) {
	tw := defaultTailwindTheme()
	b.ReportAllocs()
	b.ResetTimer()
	var sink *classList
	for i := range b.N {
		sink = tw.parse(perfTailwindSamples[i%len(perfTailwindSamples)])
	}
	_ = sink
}

func BenchmarkPerfTailwindResolve(b *testing.B) {
	tw := defaultTailwindTheme()
	lists := make([]*classList, len(perfTailwindSamples))
	for i, s := range perfTailwindSamples {
		lists[i] = tw.parse(s)
	}
	env := classEnv{
		dark:   true,
		window: Size{Width: 1280, Height: 800},
		os:     OSMacOS,
		tw:     tw,
		theme:  &defaultThemeTemplate,
	}
	var normal, important Style
	var nprops, iprops classProps
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		_ = lists[i%len(lists)].resolveInto(&env, &normal, &important, &nprops, &iprops)
	}
}

func BenchmarkPerfTailwindClassToggle(b *testing.B) {
	var active *Signal[bool]
	tree := benchTree(b, Size{Width: 400, Height: 800}, func(cx *Scope) Node {
		active = NewSignal(cx, false)
		kids := make([]Node, 100)
		for i := range kids {
			idx := i
			kids[i] = View{
				Class: perfTailwindSamples[idx%2],
				ClassFunc: func() string {
					if active.Get() {
						return "bg-blue-600 text-white border-blue-700"
					}
					return "bg-zinc-100 text-zinc-800 border-zinc-300"
				},
			}
		}
		return View{Style: Style{Direction: Column, Gap: 4}, Children: kids}
	})
	commitEach(b, tree, func(i int) { active.Set(i%2 == 0) })
}

// ---------------------------------------------------------------------------
// Text & text_batch benchmarks
// ---------------------------------------------------------------------------

func BenchmarkPerfTextApproxMeasureLayout(b *testing.B) {
	eng := ApproxTextEngine{}
	single := &driver.AttributedText{
		Text:  "Status: Connected to workspace server",
		Style: driver.TextStyle{Font: driver.Font{Size: 14}},
	}
	multi := &driver.AttributedText{
		Text:  strings.Repeat("The quick brown fox jumps over the lazy dog in a terminal buffer. ", 8),
		Style: driver.TextStyle{Font: driver.Font{Size: 14}},
	}
	b.Run("single_line", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			p := eng.Prepare(single)
			sz := p.Measure(400)
			l := p.Layout(sz)
			l.Release()
			p.Release()
		}
	})
	b.Run("multi_line_wrap", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			p := eng.Prepare(multi)
			sz := p.Measure(240)
			l := p.Layout(sz)
			l.Release()
			p.Release()
		}
	})
}

func BenchmarkPerfTextBatchCommit(b *testing.B) {
	const msgCount = 80
	root := NewRoot(RootOptions{Post: func(func()) {}, Clock: NewManualClock(time.Unix(0, 0)), RequestFrame: func() {}})
	defer root.Dispose()
	eng := &batchTrackingEngine{base: ApproxTextEngine{}}
	tree := NewTree(root, eng)
	tree.Resize(Size{Width: 480, Height: 720}, Geometry{})

	sigs := make([]*Signal[string], msgCount)
	for i := range sigs {
		sigs[i] = NewSignal(root, fmt.Sprintf("[0-%03d] hello world message payload %d", i, i))
	}
	tree.Mount(func(*Scope) Node {
		kids := make([]Node, msgCount)
		for i := range msgCount {
			s := sigs[i]
			kids[i] = View{
				Style: Style{Direction: Row, Gap: 8, Padding: All(6)},
				Children: []Node{
					View{Style: Style{Width: Pt(36), Height: Pt(36)}},
					View{
						Style:    Style{Direction: Column, FlexGrow: 1, Padding: All(4)},
						Children: []Node{Text{ContentFunc: s.Get, Style: Style{FontSize: 14}}},
					},
				},
			}
		}
		return View{Style: Style{Width: Pt(480), Direction: Column, Gap: 4}, Children: kids}
	})
	tree.Commit()

	commitEach(b, tree, func(i int) {
		root.Batch(func() {
			for j, s := range sigs {
				s.Set(fmt.Sprintf("[%d-%03d] updated message payload text %d", i+1, j, j))
			}
		})
	})
}
