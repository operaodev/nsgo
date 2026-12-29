package project

import (
	"strings"
	"testing"
)

func TestAppleDevices(t *testing.T) {
	for yaml, want := range map[string][2]bool{
		"name: A\n":                                       {true, true},
		"name: A\napple:\n  devices:\n":                   {true, true},
		"name: A\napple:\n  devices: [iphone]\n":          {true, false},
		"name: A\napple:\n  devices: [ipad]\n":            {false, true},
		"name: A\napple:\n  devices: [iphone, ipad]\n":    {true, true},
		"name: A\napple: {devices: [iphone], info: {}}\n": {true, false},
	} {
		cfg, err := loadConfigYAML(t, yaml)
		if err != nil {
			t.Errorf("%q: %v", yaml, err)
			continue
		}
		if got := [2]bool{cfg.IOSSupports("iphone"), cfg.IOSSupports("ipad")}; got != want {
			t.Errorf("%q supports iphone, ipad = %v, want %v", yaml, got, want)
		}
	}
	for yaml, want := range map[string]string{
		"devices: []":           "apple.devices is empty",
		"devices: [iPhone]":     `apple.devices has "iPhone"; use iphone or ipad`,
		"devices: [ipad, ipad]": `apple.devices repeats "ipad"`,
		"{devices: [iphone], orientations: [portrait]}":     "apple.orientations are an iPad's",
		"{devices: [iphone], info: {UIDeviceFamily: [1]}}":  "set apple.devices instead",
		"{requires_full_screen: false, info: {Custom: ok}}": "",
	} {
		_, err := loadConfigYAML(t, "name: A\napple:\n  "+yaml+"\n")
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%q: error = %v, want %q", yaml, err, want)
		}
	}
}

func TestAppleInfoRefusesKeysNSGoWrites(t *testing.T) {
	for _, tc := range []struct{ key, with, want string }{
		{"UIDeviceFamily", "", "set apple.devices instead"},
		{"CFBundleName", "", "set name instead"},
		{"CFBundleIdentifier", "", "set id instead"},
		{"CFBundleShortVersionString", "", "set version instead"},
		{"CFBundleVersion", "", "set build_number instead"},
		{"UIApplicationSceneManifest", "", "set apple.multiple_scenes instead"},
		{"UIUserInterfaceStyle", "", "set appearance instead"},
		{"CADisableMinimumFrameDurationOnPhone", "", "leave it out"},
		{"CFBundleURLTypes", "", ""},
		{"CFBundleURLTypes", "url_schemes: [example]\n", "set url_schemes instead"},
		{"CFBundleDocumentTypes", "", ""},
		{"CFBundleDocumentTypes", "file_types: [{name: Doc, extensions: [doc1], platforms: [linux]}]\n", ""},
		{"CFBundleDocumentTypes", "file_types: [{name: Doc, extensions: [doc1]}]\n", "set file_types instead"},
		{"LSApplicationCategoryType", "", ""},
		{"LSApplicationCategoryType", "macos: {category: public.app-category.games}\n", "set macos.category instead"},
		{"NSRequiresAquaSystemAppearance", "", ""},
		{"NSRequiresAquaSystemAppearance", "appearance: light\n", "set appearance instead"},
		{"NSSupportsLiveActivities", "live_activities: {enabled: true}\n", "set live_activities instead"},
		{"NSCameraUsageDescription", "", ""},
	} {
		_, err := loadConfigYAML(t, "name: A\nid: com.example.a\n"+tc.with+"apple:\n  info:\n    "+tc.key+": x\n")
		if tc.want == "" {
			if err != nil {
				t.Errorf("%s with %q: %v", tc.key, tc.with, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "apple.info sets "+tc.key+",") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s with %q: error = %v, want %q", tc.key, tc.with, err, tc.want)
		}
	}
}
