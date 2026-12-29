package main

import (
	"bytes"
	"slices"
	"text/template"

	"github.com/nsgo-dev/nsgo/internal/appstartup"
)

// authenticationPolicyPath is where the Debian and Arch packages install the polkit policy of the app's authentication action, which polkit asks to be named after the namespace of its actions. polkit reads no policy from an AppImage or a Flatpak, as it trusts only those the system installed.
func (p *project) authenticationPolicyPath() string {
	return "usr/share/polkit-1/actions/" + appstartup.AuthenticationNamespace(p.ID) + ".policy"
}

// installsAuthenticationPolicy reports whether the packages install NSGo's policy: the app's build uses user authentication, or is unscanned, as it cannot know, and linux.share, whose files are share, has none of the app's own in its place, such as one whose message says more than the app's name.
func (p *project) installsAuthenticationPolicy(share []linuxPackageEntry) bool {
	if p.coreFeatures != nil && !p.coreFeatures.userAuth {
		return false
	}
	path := p.authenticationPolicyPath()
	return !slices.ContainsFunc(share, func(e linuxPackageEntry) bool { return e.name == path })
}

// authenticationPolicy is the policy with the action the Linux backend's AuthenticateUser asks polkit for. The dialog shows its message, the app's name, and never the app's own reason, as polkit takes no details from an ordinary user's process. auth_self has the user themself authenticate, and each time, where auth_self_keep would let whoever comes next in within minutes.
func (p *project) authenticationPolicy() ([]byte, error) {
	name, err := p.displayName()
	if err != nil {
		return nil, err
	}
	n, err := p.appNames()
	if err != nil {
		return nil, err
	}
	var names [][2]string
	if n != nil {
		for _, lang := range n.languages()[1:] {
			names = append(names, [2]string{desktopLocale(lang), n.names[lang]})
		}
	}
	var out bytes.Buffer
	err = authenticationPolicyTemplate.Execute(&out, map[string]any{
		"Action": appstartup.AuthenticationAction(p.ID), "Vendor": p.maintainer(), "Icon": p.ID, "Name": name, "Names": names,
	})
	return out.Bytes(), err
}

var authenticationPolicyTemplate = template.Must(template.New("policy").Funcs(template.FuncMap{"x": xmlText}).Parse(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE policyconfig PUBLIC "-//freedesktop//DTD polkit Policy Configuration 1.0//EN"
"http://www.freedesktop.org/software/polkit/policyconfig-1.dtd">
<policyconfig>
  <vendor>{{x .Vendor}}</vendor>
  <icon_name>{{x .Icon}}</icon_name>
  <action id="{{x .Action}}">
    <description>Authenticate the user</description>
    <message>{{x .Name}}</message>
{{- range .Names}}
    <message xml:lang="{{x (index . 0)}}">{{x (index . 1)}}</message>
{{- end}}
    <defaults>
      <allow_any>auth_self</allow_any>
      <allow_inactive>auth_self</allow_inactive>
      <allow_active>auth_self</allow_active>
    </defaults>
  </action>
</policyconfig>
`))
