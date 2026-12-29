package engine

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode/utf8"
)

// MaxLaunchPayload is the maximum size in bytes of a single-instance launch
// JSON payload handed off between processes on Windows and Unix.
const MaxLaunchPayload = 1 << 20

// MarshalLaunchJSON encodes l (plus an optional Windows jump-list task) as a
// JSON object matching Launch with an optional "task" field
// without linking encoding/json.
func MarshalLaunchJSON(l Launch, task string) []byte {
	est := 2
	if len(l.Files) > 0 {
		est += 12
		for _, f := range l.Files {
			est += len(f) + 3
		}
	}
	if len(l.Links) > 0 {
		est += 12
		for _, lnk := range l.Links {
			est += len(lnk) + 3
		}
	}
	if len(l.Data) > 0 {
		est += 12 + base64.StdEncoding.EncodedLen(len(l.Data))
	}
	if l.Token != "" {
		est += 12 + len(l.Token)
	}
	if l.AtLogin {
		est += len(`,"atLogin":true`)
	}
	if task != "" {
		est += 12 + len(task)
	}
	b := make([]byte, 0, est)
	b = append(b, '{')
	wrote := false
	if len(l.Files) > 0 {
		b = append(b, `"files":`...)
		b = appendJSONStringSlice(b, l.Files)
		wrote = true
	}
	if len(l.Links) > 0 {
		if wrote {
			b = append(b, ',')
		}
		b = append(b, `"links":`...)
		b = appendJSONStringSlice(b, l.Links)
		wrote = true
	}
	if len(l.Data) > 0 {
		if wrote {
			b = append(b, ',')
		}
		b = append(b, `"data":"`...)
		b = base64.StdEncoding.AppendEncode(b, l.Data)
		b = append(b, '"')
		wrote = true
	}
	if l.Token != "" {
		if wrote {
			b = append(b, ',')
		}
		b = append(b, `"token":`...)
		b = appendJSONString(b, l.Token)
		wrote = true
	}
	if l.AtLogin {
		if wrote {
			b = append(b, ',')
		}
		b = append(b, `"atLogin":true`...)
		wrote = true
	}
	if task != "" {
		if wrote {
			b = append(b, ',')
		}
		b = append(b, `"task":`...)
		b = appendJSONString(b, task)
	}
	b = append(b, '}')
	return b
}

// UnmarshalLaunchJSON decodes a JSON object produced by MarshalLaunchJSON
// (or encoding/json on Launch / Windows launch) without linking encoding/json.
func UnmarshalLaunchJSON(data []byte) (l Launch, task string, err error) {
	p := jsonScanner{b: data}
	p.skipWS()
	if !p.consume('{') {
		return l, "", errors.New("launch json: expected '{'")
	}
	p.skipWS()
	if p.consume('}') {
		return l, "", nil
	}
	for {
		p.skipWS()
		key, err := p.readString()
		if err != nil {
			return l, "", err
		}
		p.skipWS()
		if !p.consume(':') {
			return l, "", errors.New("launch json: expected ':'")
		}
		p.skipWS()
		switch {
		case strings.EqualFold(key, "files"):
			l.Files, err = p.readStringSlice()
		case strings.EqualFold(key, "links"):
			l.Links, err = p.readStringSlice()
		case strings.EqualFold(key, "token"):
			l.Token, err = p.readString()
		case strings.EqualFold(key, "atLogin"):
			switch {
			case strings.HasPrefix(string(p.b[p.i:]), "true"):
				l.AtLogin = true
				p.i += len("true")
			case strings.HasPrefix(string(p.b[p.i:]), "false"):
				l.AtLogin = false
				p.i += len("false")
			default:
				return l, "", errors.New("launch json: expected a boolean for atLogin")
			}
		case strings.EqualFold(key, "data"):
			if p.consumeNull() {
				l.Data = nil
			} else {
				var raw []byte
				raw, err = p.readStringBytes()
				if err == nil && len(raw) > 0 {
					dst := make([]byte, base64.StdEncoding.DecodedLen(len(raw)))
					var n int
					n, err = base64.StdEncoding.Decode(dst, raw)
					if err == nil {
						l.Data = dst[:n]
					}
				} else if err == nil {
					l.Data = nil
				}
			}
		case strings.EqualFold(key, "task"):
			if p.consumeNull() {
				task = ""
			} else {
				task, err = p.readString()
			}
		default:
			err = p.skipValue()
		}
		if err != nil {
			return l, "", err
		}
		p.skipWS()
		if p.consume('}') {
			return l, task, nil
		}
		if !p.consume(',') {
			return l, "", errors.New("launch json: expected ',' or '}'")
		}
	}
}

func appendJSONStringSlice(dst []byte, items []string) []byte {
	dst = append(dst, '[')
	for i, s := range items {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = appendJSONString(dst, s)
	}
	return append(dst, ']')
}

type jsonScanner struct {
	b []byte
	i int
}

func (p *jsonScanner) skipWS() {
	for p.i < len(p.b) {
		switch p.b[p.i] {
		case ' ', '\t', '\r', '\n':
			p.i++
		default:
			return
		}
	}
}

func (p *jsonScanner) consume(c byte) bool {
	if p.i < len(p.b) && p.b[p.i] == c {
		p.i++
		return true
	}
	return false
}

func (p *jsonScanner) consumeNull() bool {
	if p.i+4 <= len(p.b) && p.b[p.i] == 'n' && p.b[p.i+1] == 'u' && p.b[p.i+2] == 'l' && p.b[p.i+3] == 'l' {
		p.i += 4
		return true
	}
	return false
}

func (p *jsonScanner) readStringBytes() ([]byte, error) {
	if !p.consume('"') {
		return nil, errors.New("launch json: expected string")
	}
	start := p.i
	var out []byte
	for p.i < len(p.b) {
		c := p.b[p.i]
		if c == '"' {
			if out == nil {
				raw := p.b[start:p.i]
				p.i++
				return raw, nil
			}
			out = append(out, p.b[start:p.i]...)
			p.i++
			return out, nil
		}
		if c != '\\' {
			p.i++
			continue
		}
		out = append(out, p.b[start:p.i]...)
		p.i++
		if p.i >= len(p.b) {
			return nil, errors.New("launch json: truncated escape")
		}
		e := p.b[p.i]
		p.i++
		switch e {
		case '"', '\\', '/':
			out = append(out, e)
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			if p.i+4 > len(p.b) {
				return nil, errors.New("launch json: truncated unicode escape")
			}
			r, ok := parseHex4Bytes(p.b[p.i : p.i+4])
			if !ok {
				return nil, errors.New("launch json: invalid unicode escape")
			}
			p.i += 4
			if r >= 0xd800 && r <= 0xdbff && p.i+6 <= len(p.b) && p.b[p.i] == '\\' && p.b[p.i+1] == 'u' {
				if r2, ok := parseHex4Bytes(p.b[p.i+2 : p.i+6]); ok && r2 >= 0xdc00 && r2 <= 0xdfff {
					r = 0x10000 + ((r - 0xd800) << 10) + (r2 - 0xdc00)
					p.i += 6
				}
			}
			out = utf8.AppendRune(out, r)
		default:
			return nil, errors.New("launch json: invalid escape")
		}
		start = p.i
	}
	return nil, errors.New("launch json: unterminated string")
}

func (p *jsonScanner) readString() (string, error) {
	raw, err := p.readStringBytes()
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (p *jsonScanner) readStringSlice() ([]string, error) {
	if p.consumeNull() {
		return nil, nil
	}
	if !p.consume('[') {
		return nil, errors.New("launch json: expected '['")
	}
	p.skipWS()
	if p.consume(']') {
		return nil, nil
	}
	var out []string
	for {
		p.skipWS()
		s, err := p.readString()
		if err != nil {
			return nil, err
		}
		out = append(out, s)
		p.skipWS()
		if p.consume(']') {
			return out, nil
		}
		if !p.consume(',') {
			return nil, errors.New("launch json: expected ',' or ']'")
		}
	}
}

func (p *jsonScanner) skipValue() error {
	p.skipWS()
	if p.i >= len(p.b) {
		return errors.New("launch json: unexpected end")
	}
	switch p.b[p.i] {
	case '"':
		_, err := p.readStringBytes()
		return err
	case '{':
		p.i++
		p.skipWS()
		if p.consume('}') {
			return nil
		}
		for {
			p.skipWS()
			if _, err := p.readStringBytes(); err != nil {
				return err
			}
			p.skipWS()
			if !p.consume(':') {
				return errors.New("launch json: expected ':'")
			}
			if err := p.skipValue(); err != nil {
				return err
			}
			p.skipWS()
			if p.consume('}') {
				return nil
			}
			if !p.consume(',') {
				return errors.New("launch json: expected ','")
			}
		}
	case '[':
		p.i++
		p.skipWS()
		if p.consume(']') {
			return nil
		}
		for {
			if err := p.skipValue(); err != nil {
				return err
			}
			p.skipWS()
			if p.consume(']') {
				return nil
			}
			if !p.consume(',') {
				return errors.New("launch json: expected ','")
			}
		}
	default:
		for p.i < len(p.b) {
			switch p.b[p.i] {
			case ',', '}', ']', ' ', '\t', '\r', '\n':
				return nil
			}
			p.i++
		}
		return nil
	}
}
