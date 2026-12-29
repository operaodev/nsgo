package systemproxy

import "testing"

func TestSettingFor(t *testing.T) {
	for _, test := range []struct{ setting, http, https string }{
		{"", "", ""},
		{"proxy.example:8080", "http://proxy.example:8080", "http://proxy.example:8080"},
		{"http://proxy.example:8080/", "http://proxy.example:8080/", "http://proxy.example:8080/"},
		{"http=a.example:80;https=b.example:8443;ftp=c.example:21", "http://a.example:80", "http://b.example:8443"},
		{"HTTPS=b.example:8443 socks=s.example:1080", "socks5://s.example:1080", "http://b.example:8443"},
		{"http=a.example:80", "http://a.example:80", ""},
		{"https=https://b.example:8443", "", "https://b.example:8443"},
		{"https=", "", ""},
	} {
		if got := settingFor(test.setting, "http"); got != test.http {
			t.Errorf("%q for http: %q, want %q", test.setting, got, test.http)
		}
		if got := settingFor(test.setting, "https"); got != test.https {
			t.Errorf("%q for https: %q, want %q", test.setting, got, test.https)
		}
	}
}

func TestBypasses(t *testing.T) {
	for _, test := range []struct {
		exceptions, target string
		want               bool
	}{
		{"", "https://api.example.com/", false},
		{"api.example.com", "https://api.example.com/", true},
		{"example.com", "https://api.example.com/", false},
		{"*.example.com", "https://API.example.com/", true},
		{"*.example.com", "https://example.com/", false},
		{"other.example; *.Example.com", "https://api.example.com/", true},
		{"192.168.*", "http://192.168.1.20/", true},
		{"10.*.7", "http://10.0.0.7/", true},
		{"10.*.7", "http://10.0.0.8/", false},
		{"<local>", "http://intranet/", true},
		{"<local>", "http://intranet.example/", false},
		{"<local>", "http://[2001:db8::1]/", false},
		{"http://*.example.com", "https://api.example.com/", false},
		{"https://*.example.com", "https://api.example.com/", true},
		{"api.example.com:8443", "https://api.example.com:8443/", true},
		{"api.example.com:8443", "https://api.example.com/", false},
		{"api.example.com:443", "https://api.example.com/", true},
		{"[2001:db8::1]:443", "https://[2001:db8::1]/", true},
		{"2001:db8::1", "https://[2001:db8::1]/", true},
		{"*", "https://api.example.com/", true},
		{"a*a", "https://a/", false},
	} {
		if got := bypasses(test.exceptions, test.target); got != test.want {
			t.Errorf("bypasses(%q, %s) = %v", test.exceptions, test.target, got)
		}
	}
}
