package systemproxy

import (
	"net/url"
	"strings"
)

// The strings of Windows' proxy settings, as WinHttpGetIEProxyConfigForCurrentUser returns them, are read here, in a file of every target, so that they are tested on each.

// settingFor is the proxy for scheme among those of a proxy setting, such as "proxy:8080" for every scheme or "http=proxy:8080;https=secure:8443;socks=proxy:1080", or "" where it names none.
func settingFor(setting, scheme string) string {
	var all, socks string
	for _, entry := range settingFields(setting) {
		kind, server, ok := strings.Cut(entry, "=")
		switch {
		case !ok:
			if all == "" {
				all = settingProxy("http", entry)
			}
		case strings.EqualFold(kind, scheme):
			return settingProxy("http", server)
		case strings.EqualFold(kind, "socks"):
			socks = settingProxy("socks5", server)
		}
	}
	if all != "" {
		return all
	}
	return socks
}

// settingProxy is server's URL, which speaks scheme unless it says otherwise.
func settingProxy(scheme, server string) string {
	if server == "" {
		return ""
	}
	if strings.Contains(server, "://") {
		return server
	}
	return scheme + "://" + server
}

// bypasses reports whether the setting's exceptions, such as "*.example.com;192.168.*;<local>", have target reached directly.
func bypasses(exceptions, target string) bool {
	u, err := url.Parse(target)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	for _, exception := range settingFields(strings.ToLower(exceptions)) {
		if exception == "<local>" {
			if !strings.ContainsAny(host, ".:") {
				return true
			}
			continue
		}
		if scheme, rest, ok := strings.Cut(exception, "://"); ok {
			if scheme != u.Scheme {
				continue
			}
			exception = rest
		}
		pattern, only := exception, ""
		if i := strings.LastIndexByte(exception, ':'); i >= 0 && (strings.Count(exception, ":") == 1 || strings.HasSuffix(exception[:i], "]")) {
			pattern, only = exception[:i], exception[i+1:]
		}
		pattern = strings.TrimSuffix(strings.TrimPrefix(pattern, "["), "]")
		if (only == "" || only == port) && matchesWildcard(pattern, host) {
			return true
		}
	}
	return false
}

// settingFields splits a setting's list, whose separators are semicolons and whitespace.
func settingFields(list string) []string {
	return strings.FieldsFunc(list, func(r rune) bool { return r == ';' || r == ' ' || r == '\t' || r == '\r' || r == '\n' })
}

// matchesWildcard matches all of s, where each * of pattern stands for any run of characters.
func matchesWildcard(pattern, s string) bool {
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == s
	}
	s, ok := strings.CutPrefix(s, parts[0])
	if !ok {
		return false
	}
	for _, part := range parts[1 : len(parts)-1] {
		i := strings.Index(s, part)
		if i < 0 {
			return false
		}
		s = s[i+len(part):]
	}
	return strings.HasSuffix(s, parts[len(parts)-1])
}
