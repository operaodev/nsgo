package terminal

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func benchMirrorChunks(payload []byte, chunkSize int) [][]byte {
	var chunks [][]byte
	for len(payload) > 0 {
		n := min(len(payload), chunkSize)
		chunks = append(chunks, payload[:n])
		payload = payload[n:]
	}
	return chunks
}

func makeBenchASCII64KB() []byte {
	var b bytes.Buffer
	line := "2026-12-27T12:00:00Z INFO worker/pool processed batch item=000000 status=ok latency=1.2ms\r\n"
	for i := 0; b.Len() < 64<<10; i++ {
		fmt.Fprintf(&b, "%05d %s", i, line)
	}
	return b.Bytes()[:64<<10]
}

func makeBenchSGRColor64KB() []byte {
	var b bytes.Buffer
	for i := 0; b.Len() < 64<<10; i++ {
		fg := 16 + (i*7)%216
		r, g, bl := (i*29)%256, (i*53)%256, (i*97)%256
		fmt.Fprintf(&b, "\x1b[1;38;5;%dm[%05d]\x1b[0m \x1b[38;2;%d;%d;%dm\x1b[48;5;236mkey=%d\x1b[0m \x1b[3;4mvalue=ok\x1b[0m plain text tail\r\n",
			fg, i, r, g, bl, i)
	}
	return b.Bytes()[:64<<10]
}

func makeBenchCursorRedraw64KB(rows int) []byte {
	var b bytes.Buffer
	spin := `|/-\`
	for i := 0; b.Len() < 64<<10; i++ {
		// Redraw a handful of rows in place without scrolling; leave most rows untouched.
		r1 := (i % (rows - 4)) + 1
		r2 := ((i + 1) % (rows - 4)) + 1
		fmt.Fprintf(&b, "\x1b[%d;1H\x1b[1;36m[%c]\x1b[0m task %04d progress %3d%% \x1b[32m%s\x1b[0m\x1b[K",
			r1, spin[i%len(spin)], i, i%101, strings.Repeat("#", (i%20)+1))
		fmt.Fprintf(&b, "\x1b[%d;1Hstatus: active workers=%d pending=%d\x1b[K",
			r2, (i%8)+1, (i*3)%100)
	}
	return b.Bytes()[:64<<10]
}

func makeBenchUTF8CJK64KB() []byte {
	var b bytes.Buffer
	for i := 0; b.Len() < 64<<10; i++ {
		fmt.Fprintf(&b, "%04d 你好世界 ターミナル高速化テスト 🚀🔥 cafe\u0301 \x1b[38;5;%dm日本語とASCII混在\x1b[0m\r\n",
			i, 31+(i%6))
	}
	// Truncate cleanly on a line boundary so we never split a multi-byte rune.
	data := b.Bytes()
	if len(data) > 64<<10 {
		if nl := bytes.LastIndexByte(data[:64<<10], '\n'); nl > 0 {
			data = data[:nl+1]
		}
	}
	return data
}

func BenchmarkMirrorFrame(b *testing.B) {
	if err := Load(); err != nil {
		b.Skip(err)
	}
	const (
		cols      = 120
		rows      = 36
		chunkSize = 4096
	)
	cases := []struct {
		name    string
		payload []byte
	}{
		{"ASCII64KB", makeBenchASCII64KB()},
		{"SGRColor64KB", makeBenchSGRColor64KB()},
		{"CursorRedraw64KB", makeBenchCursorRedraw64KB(rows)},
		{"UTF8CJK64KB", makeBenchUTF8CJK64KB()},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			chunks := benchMirrorChunks(tc.payload, chunkSize)
			term, err := New(Options{Conn: newPipe(), Scrollback: 256 << 10})
			if err != nil {
				b.Fatal(err)
			}
			defer term.Close()
			term.Resize(cols, rows)
			m, err := term.NewMirror()
			if err != nil {
				b.Fatal(err)
			}
			defer m.Close()

			// Warm up initial restart frame.
			term.Feed(chunks[0])
			_, _ = m.Frame()

			b.SetBytes(int64(len(tc.payload)))
			b.ReportAllocs()
			b.ResetTimer()
			var sink int
			for b.Loop() {
				for _, ch := range chunks {
					term.Feed(ch)
					f, _ := m.Frame()
					sink += len(f)
				}
			}
			if sink == 0 {
				b.Fatal("empty frames")
			}
		})
	}
}
