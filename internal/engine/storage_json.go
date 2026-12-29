package engine

import (
	"bytes"
	"errors"
	"maps"
	"slices"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// encodeStringMap encodes entries as a JSON object without importing encoding/json,
// keeping reflect and encoding/json unlinked from apps that do not otherwise use JSON.
func encodeStringMap(entries map[string]string) []byte {
	if len(entries) == 0 {
		return []byte("{}")
	}
	keys := slices.Sorted(maps.Keys(entries))
	est := 2
	for _, k := range keys {
		est += len(k) + len(entries[k]) + 6
	}
	b := make([]byte, 0, est)
	b = append(b, '{')
	for i, k := range keys {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendJSONString(b, k)
		b = append(b, ':')
		b = appendJSONString(b, entries[k])
	}
	b = append(b, '}')
	return b
}

func appendJSONString(b []byte, s string) []byte {
	b = append(b, '"')
	start := 0
	for i := 0; i < len(s); {
		if c := s[i]; c < utf8.RuneSelf {
			if c >= 0x20 && c != '"' && c != '\\' && c != '<' && c != '>' && c != '&' {
				i++
				continue
			}
			b = append(b, s[start:i]...)
			switch c {
			case '"', '\\':
				b = append(b, '\\', c)
			case '\b':
				b = append(b, '\\', 'b')
			case '\f':
				b = append(b, '\\', 'f')
			case '\n':
				b = append(b, '\\', 'n')
			case '\r':
				b = append(b, '\\', 'r')
			case '\t':
				b = append(b, '\\', 't')
			default:
				const hex = "0123456789abcdef"
				b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xf])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			b = append(b, s[start:i]...)
			b = append(b, `\ufffd`...)
			i++
			start = i
			continue
		}
		if r == '\u2028' || r == '\u2029' {
			b = append(b, s[start:i]...)
			b = append(b, `\u202`...)
			b = append(b, byte('8'+(r-'\u2028')))
			i += size
			start = i
			continue
		}
		i += size
	}
	b = append(b, s[start:]...)
	b = append(b, '"')
	return b
}

// appendChange appends c to b as a line of the storage log: a JSON array,
// ["set", key, value], ["remove", key] or ["clear"], and a line feed, which
// no JSON string holds raw.
func appendChange(b []byte, c driver.StorageChange) []byte {
	if b == nil {
		b = make([]byte, 0, len(c.Key)+len(c.Value)+16)
	}
	switch c.Op {
	case driver.StorageSet:
		b = append(b, `["set",`...)
		b = appendJSONString(b, c.Key)
		b = append(b, ',')
		b = appendJSONString(b, c.Value)
	case driver.StorageRemove:
		b = append(b, `["remove",`...)
		b = appendJSONString(b, c.Key)
	case driver.StorageClear:
		b = append(b, `["clear"`...)
	default:
		return b
	}
	return append(b, ']', '\n')
}

// decodeChange returns the change a line of the storage log holds, without
// its line feed, and false when it holds none.
func decodeChange(line []byte) (driver.StorageChange, bool) {
	p := jsonParser{b: line}
	p.skipWS()
	if !p.consumeByte('[') {
		return driver.StorageChange{}, false
	}
	p.skipWS()
	if p.consumeByte(']') {
		return driver.StorageChange{}, false
	}
	op, err := p.readStringBytes()
	if err != nil {
		return driver.StorageChange{}, false
	}
	p.skipWS()
	switch string(op) {
	case "clear":
		if !p.consumeByte(']') {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		if p.i != len(p.b) {
			return driver.StorageChange{}, false
		}
		return driver.StorageChange{Op: driver.StorageClear}, true
	case "remove":
		if !p.consumeByte(',') {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		key, err := p.readString()
		if err != nil {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		if !p.consumeByte(']') {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		if p.i != len(p.b) {
			return driver.StorageChange{}, false
		}
		return driver.StorageChange{Op: driver.StorageRemove, Key: key}, true
	case "set":
		if !p.consumeByte(',') {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		key, err := p.readString()
		if err != nil {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		if !p.consumeByte(',') {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		val, err := p.readString()
		if err != nil {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		if !p.consumeByte(']') {
			return driver.StorageChange{}, false
		}
		p.skipWS()
		if p.i != len(p.b) {
			return driver.StorageChange{}, false
		}
		return driver.StorageChange{Op: driver.StorageSet, Key: key, Value: val}, true
	default:
		return driver.StorageChange{}, false
	}
}

// replayLog applies the whole changes log holds to entries, when not nil,
// skipping a complete line that is not a whole change and stopping at a
// final line without its line feed, a torn append. It returns the bytes of
// the log through its last complete line and whether a complete line was
// not a whole change.
func replayLog(entries map[string]string, log []byte) (int64, bool) {
	var end int64
	damaged := false
	for {
		i := bytes.IndexByte(log[end:], '\n')
		if i < 0 {
			break
		}
		next := end + int64(i) + 1
		c, ok := decodeChange(log[end : end+int64(i)])
		if !ok {
			damaged = true
		} else if entries != nil {
			applyChange(entries, c)
		}
		end = next
	}
	return end, damaged
}

// wholeLogLines returns log's complete lines that are whole changes,
// dropping any damaged line and a trailing torn line.
func wholeLogLines(log []byte) []byte {
	var valid []byte
	for start := 0; ; {
		i := bytes.IndexByte(log[start:], '\n')
		if i < 0 {
			return valid
		}
		end := start + i + 1
		if _, ok := decodeChange(log[start : end-1]); ok {
			valid = append(valid, log[start:end]...)
		}
		start = end
	}
}

func applyChange(entries map[string]string, c driver.StorageChange) {
	switch c.Op {
	case driver.StorageSet:
		entries[c.Key] = c.Value
	case driver.StorageRemove:
		delete(entries, c.Key)
	case driver.StorageClear:
		clear(entries)
	}
}

var errInvalidStorageJSON = errors.New("invalid storage JSON")

// decodeStringMap decodes a JSON object (or null) of string values into a map.
func decodeStringMap(data []byte) (map[string]string, error) {
	p := jsonParser{b: data}
	p.skipWS()
	if p.consumeLiteral("null") {
		p.skipWS()
		if p.i != len(p.b) {
			return nil, errInvalidStorageJSON
		}
		return nil, nil
	}
	if !p.consumeByte('{') {
		return nil, errInvalidStorageJSON
	}
	p.skipWS()
	out := map[string]string{}
	if p.consumeByte('}') {
		p.skipWS()
		if p.i != len(p.b) {
			return nil, errInvalidStorageJSON
		}
		return out, nil
	}
	for {
		p.skipWS()
		k, err := p.readString()
		if err != nil {
			return nil, err
		}
		p.skipWS()
		if !p.consumeByte(':') {
			return nil, errInvalidStorageJSON
		}
		p.skipWS()
		v, err := p.readString()
		if err != nil {
			return nil, err
		}
		out[k] = v
		p.skipWS()
		if p.consumeByte('}') {
			break
		}
		if !p.consumeByte(',') {
			return nil, errInvalidStorageJSON
		}
	}
	p.skipWS()
	if p.i != len(p.b) {
		return nil, errInvalidStorageJSON
	}
	return out, nil
}

type jsonParser struct {
	b []byte
	i int
}

func (p *jsonParser) skipWS() {
	for p.i < len(p.b) {
		switch p.b[p.i] {
		case ' ', '\t', '\r', '\n':
			p.i++
		default:
			return
		}
	}
}

func (p *jsonParser) consumeByte(c byte) bool {
	if p.i < len(p.b) && p.b[p.i] == c {
		p.i++
		return true
	}
	return false
}

func (p *jsonParser) consumeLiteral(lit string) bool {
	if len(p.b)-p.i < len(lit) {
		return false
	}
	for j := range len(lit) {
		if p.b[p.i+j] != lit[j] {
			return false
		}
	}
	p.i += len(lit)
	return true
}

func (p *jsonParser) readStringBytes() ([]byte, error) {
	if !p.consumeByte('"') {
		return nil, errInvalidStorageJSON
	}
	start := p.i
	var buf []byte
	for p.i < len(p.b) {
		c := p.b[p.i]
		if c == '"' {
			if buf == nil {
				raw := p.b[start:p.i]
				p.i++
				return raw, nil
			}
			buf = append(buf, p.b[start:p.i]...)
			p.i++
			return buf, nil
		}
		if c < 0x20 {
			return nil, errInvalidStorageJSON
		}
		if c == '\\' {
			buf = append(buf, p.b[start:p.i]...)
			p.i++
			if p.i >= len(p.b) {
				return nil, errInvalidStorageJSON
			}
			esc := p.b[p.i]
			p.i++
			switch esc {
			case '"', '\\', '/':
				buf = append(buf, esc)
			case 'b':
				buf = append(buf, '\b')
			case 'f':
				buf = append(buf, '\f')
			case 'n':
				buf = append(buf, '\n')
			case 'r':
				buf = append(buf, '\r')
			case 't':
				buf = append(buf, '\t')
			case 'u':
				r, err := p.readHex4()
				if err != nil {
					return nil, err
				}
				if utf16.IsSurrogate(r) {
					if p.i+6 <= len(p.b) && p.b[p.i] == '\\' && p.b[p.i+1] == 'u' {
						saved := p.i
						p.i += 2
						r2, err := p.readHex4()
						if err == nil {
							r = utf16.DecodeRune(r, r2)
						} else {
							p.i = saved
							r = utf8.RuneError
						}
					} else {
						r = utf8.RuneError
					}
				}
				buf = utf8.AppendRune(buf, r)
			default:
				return nil, errInvalidStorageJSON
			}
			start = p.i
			continue
		}
		p.i++
	}
	return nil, errInvalidStorageJSON
}

func (p *jsonParser) readString() (string, error) {
	raw, err := p.readStringBytes()
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func hexNibble(c byte) (uint32, bool) {
	switch {
	case c >= '0' && c <= '9':
		return uint32(c - '0'), true
	case c >= 'a' && c <= 'f':
		return uint32(c - 'a' + 10), true
	case c >= 'A' && c <= 'F':
		return uint32(c - 'A' + 10), true
	default:
		return 0, false
	}
}

func parseHex4Bytes(b []byte) (rune, bool) {
	if len(b) < 4 {
		return 0, false
	}
	d0, ok0 := hexNibble(b[0])
	d1, ok1 := hexNibble(b[1])
	d2, ok2 := hexNibble(b[2])
	d3, ok3 := hexNibble(b[3])
	if !(ok0 && ok1 && ok2 && ok3) {
		return 0, false
	}
	return rune(d0<<12 | d1<<8 | d2<<4 | d3), true
}

func (p *jsonParser) readHex4() (rune, error) {
	if p.i+4 > len(p.b) {
		return 0, errInvalidStorageJSON
	}
	r, ok := parseHex4Bytes(p.b[p.i : p.i+4])
	if !ok {
		return 0, errInvalidStorageJSON
	}
	p.i += 4
	return r, nil
}
