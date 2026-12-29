package appstartup

import "testing"

// polkit names actions in letters of either case, digits, periods and hyphens (polkit(8), "Declaring actions"), so an ID's other characters give way to hyphens, and an app without an ID has no action.
func TestAuthenticationAction(t *testing.T) {
	for id, want := range map[string]string{
		"dev.example.app":    "dev.example.app.authenticate",
		"dev.Example-2.App":  "dev.Example-2.App.authenticate",
		"dev.example.my_app": "dev.example.my-app.authenticate",
		"dev.example.über&":  "dev.example.-ber-.authenticate",
		"":                   "",
	} {
		if got := AuthenticationAction(id); got != want {
			t.Errorf("AuthenticationAction(%q) = %q, want %q", id, got, want)
		}
	}
}
