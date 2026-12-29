package main

import (
	"encoding/xml"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/appstartup"
)

// The Debian and Arch packages install a polkit policy with the action the Linux backend asks polkit for, whatever the app's ID holds, which has the user authenticate anew each time and shows the app's name in their language; the AppImage and the Flatpak hold none, as polkit would not read it.
func TestLinuxAuthenticationPolicy(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"App": "binary"})
	catalogs := t.TempDir()
	writeFiles(t, catalogs, map[string]string{
		"en.yaml":      "appName: Locks & <Keys>\n",
		"zh-Hans.yaml": "appName: 锁 & 钥匙\n",
	})
	p := &project{Dir: dir, Name: "Locks", ID: "dev.Example.my_app", Version: "1.0.0"}
	p.Linux.Maintainer = "Jo & Co <jo@example.com>"
	p.I18n.Dir, p.I18n.Source = catalogs, "en"
	files, err := linuxPackageFiles(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	deb, err := debPackage(p, files, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := archPackage(p, files, "amd64")
	if err != nil {
		t.Fatal(err)
	}
	const path = "usr/share/polkit-1/actions/dev.Example.my-app.policy"
	policy := tarFiles(t, arMembers(t, deb)["data.tar.gz"])["./"+path]
	if arch := tarFiles(t, pkg)[path]; policy == "" || arch != policy {
		t.Fatalf("the .deb's policy is %q, the Arch package's %q", policy, arch)
	}
	for _, f := range files {
		if f.name == path && f.mode != 0o644 {
			t.Errorf("the policy's mode is %o", f.mode)
		}
	}
	var got struct {
		Vendor string `xml:"vendor"`
		Icon   string `xml:"icon_name"`
		Action []struct {
			ID          string `xml:"id,attr"`
			Description string `xml:"description"`
			Message     []struct {
				Lang string `xml:"http://www.w3.org/XML/1998/namespace lang,attr"`
				Text string `xml:",chardata"`
			} `xml:"message"`
			Any      string `xml:"defaults>allow_any"`
			Inactive string `xml:"defaults>allow_inactive"`
			Active   string `xml:"defaults>allow_active"`
		} `xml:"action"`
	}
	if err := xml.Unmarshal([]byte(policy), &got); err != nil {
		t.Fatalf("%v in\n%s", err, policy)
	}
	if got.Vendor != p.Linux.Maintainer || got.Icon != p.ID || len(got.Action) != 1 {
		t.Fatalf("the policy is %+v", got)
	}
	a := got.Action[0]
	if a.ID != appstartup.AuthenticationAction(p.ID) || a.ID != "dev.Example.my-app.authenticate" || a.Description == "" {
		t.Errorf("the action is %+v", a)
	}
	if a.Any != "auth_self" || a.Inactive != "auth_self" || a.Active != "auth_self" {
		t.Errorf("the action allows %q, %q inactive and %q active, want auth_self", a.Any, a.Inactive, a.Active)
	}
	messages := map[string]string{}
	for _, m := range a.Message {
		messages[m.Lang] = m.Text
	}
	if want := map[string]string{"": "Locks & <Keys>", "zh_CN": "锁 & 钥匙"}; !maps.Equal(messages, want) {
		t.Errorf("the messages are %q, want %q", messages, want)
	}

	entries, err := appDirEntries(p, dir)
	if err != nil {
		t.Fatal(err)
	}
	if i := slices.IndexFunc(entries, func(e linuxPackageEntry) bool {
		return strings.Contains(e.name, "polkit") || strings.HasSuffix(e.name, ".policy")
	}); i >= 0 {
		t.Errorf("the AppImage holds %s", entries[i].name)
	}
}

// A release build that never authenticates its user installs no policy, one that nsgo could not scan does, and the app's own policy in linux.share takes the place of NSGo's.
func TestLinuxAuthenticationPolicyOnlyWhereUsed(t *testing.T) {
	const path = "usr/share/polkit-1/actions/dev.example.app.policy"
	share := t.TempDir()
	writeFiles(t, share, map[string]string{"polkit-1/actions/dev.example.app.policy": "own"})
	for _, tc := range []struct {
		name     string
		features *coreFeatureUsage
		share    string
		want     func(policy string) bool
	}{
		{"unscanned", nil, "", func(s string) bool { return strings.Contains(s, "dev.example.app.authenticate") }},
		{"used", &coreFeatureUsage{userAuth: true}, "", func(s string) bool { return strings.Contains(s, "dev.example.app.authenticate") }},
		{"unused", &coreFeatureUsage{}, "", func(s string) bool { return s == "" }},
		{"the app's own", nil, share, func(s string) bool { return s == "own" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{"App": "binary"})
			p := &project{Dir: dir, Name: "App", ID: "dev.example.app", Version: "1.0.0", coreFeatures: tc.features}
			p.Linux.Share = tc.share
			files, err := linuxPackageFiles(p, dir)
			if err != nil {
				t.Fatal(err)
			}
			var policy string
			for _, f := range files {
				if f.name == path {
					policy += string(f.data)
				}
			}
			if !tc.want(policy) {
				t.Errorf("the policy is %q", policy)
			}
		})
	}
}
