package tailwind

import "testing"

var benchCommonClasses = []string{
	"flex flex-col items-center justify-between gap-4 p-4 px-2 mt-auto w-1/2 h-12",
	"bg-white text-lg font-bold text-zinc-900 rounded-lg border-2 border-red-500 opacity-50 z-10",
	"inline-flex items-center justify-center rounded-md text-sm font-medium bg-primary text-primary-foreground h-9 px-4 py-2",
	"grid grid-cols-3 grid-rows-2 col-span-2 row-span-full auto-cols-fr place-items-center gap-x-4 gap-y-2",
	"relative flex w-full min-w-0 flex-1 flex-col overflow-hidden rounded-xl border border-border bg-card text-card-foreground shadow-sm",
	"transition-opacity duration-200 ease-in-out delay-75 animate-spin blur-sm brightness-110 backdrop-blur-md",
	"aspect-video object-cover object-top overflow-hidden overflow-y-auto whitespace-nowrap truncate tabular-nums",
	"bg-gradient-to-r from-blue-500 via-purple-500 to-pink-500 -translate-x-1/2 rotate-45 scale-105 skew-x-6",
}

var benchVariantClasses = []string{
	"dark:bg-black hover:bg-zinc-100 active:bg-zinc-200 disabled:opacity-50 group-hover:text-red-500 group-hover/item:underline",
	"peer-checked:bg-blue-500 peer-focus/input:border-blue-500 group/card peer/toggle",
	"md:w-1/2 max-sm:hidden min-[300px]:p-1 @md:flex-row @max-sm:hidden @container @container/main",
	"has-[>img]:p-0 first:mt-0 last:mb-0 odd:bg-zinc-50 even:bg-white",
	"[&>div]:p-2 [&:hover]:opacity-80 placeholder:text-zinc-400 selection:bg-blue-500/20",
	"ios:pt-4 android:pt-2 web:p-2 portrait:flex-col landscape:flex-row dark:hover:bg-zinc-800/80",
}

var benchArbitraryClasses = []string{
	"w-[120px] h-[3.5rem] max-w-[80%] min-h-[240px] gap-[10px] p-[12px]",
	"bg-[#1e293b] text-[rgb(12_34_56)] border-[rgba(255,0,0,0.5)] fill-[hsl(210,50%,40%)] bg-[rebeccapurple]",
	"shadow-[0_6px_20px_rgba(20,20,10,0.08)] inset-shadow-[0_1px_0_#ffffff] text-shadow-md",
	"grid-cols-[200px_1fr_minmax(100px,2fr)] pt-[env(safe-area-inset-top)] pb-[calc(env(safe-area-inset-bottom)+12px)]",
	"ease-[cubic-bezier(0.4,0,0.2,1)] transition-[opacity,transform,background-color] duration-[250ms]",
}

var benchUnknownClasses = []string{
	"flex not-a-class p-4 bg-brand text-brand-foreground rounded-nope",
	"bogus:p-4 hover:also-bogus bg-red-999 text-unknown-500 p-foo gap-bar",
	"bg-field-border text-accent-fill border-surface-hover text-primary-foreground",
}

func BenchmarkUnknownClassesCommon(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, s := range benchCommonClasses {
			if got := UnknownClasses(s); len(got) != 0 {
				b.Fatalf("unexpected unknown: %v", got)
			}
		}
	}
}

func BenchmarkUnknownClassesVariants(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, s := range benchVariantClasses {
			if got := UnknownClasses(s); len(got) != 0 {
				b.Fatalf("unexpected unknown: %v", got)
			}
		}
	}
}

func BenchmarkUnknownClassesArbitrary(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, s := range benchArbitraryClasses {
			if got := UnknownClasses(s); len(got) != 0 {
				b.Fatalf("unexpected unknown: %v", got)
			}
		}
	}
}

func BenchmarkUnknownClassesWithUnknowns(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		for _, s := range benchUnknownClasses {
			_ = UnknownClasses(s)
		}
	}
}

func BenchmarkCheckTokenSingle(b *testing.B) {
	tokens := []struct {
		name  string
		token string
	}{
		{"Keyword", "flex"},
		{"Spacing", "px-4"},
		{"ColorPalette", "bg-zinc-900"},
		{"ColorThemeKebab", "bg-field-border"},
		{"Rounded", "rounded-lg"},
		{"Opacity", "opacity-50"},
		{"VariantColor", "hover:bg-blue-500/50"},
		{"ObjectFit", "object-cover"},
	}
	for _, tc := range tokens {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				if !CheckToken(tc.token, nil) {
					b.Fatalf("unexpected false for %q", tc.token)
				}
			}
		})
	}
}
