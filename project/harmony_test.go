package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHarmonyPackagingSettingsValidation(t *testing.T) {
	load := func(t *testing.T, yaml string) (*Config, error) {
		t.Helper()
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "nsgo.yaml"), []byte(yaml), 0o644); err != nil {
			t.Fatal(err)
		}
		return Load(dir)
	}

	cfg, err := load(t, "name: App\nharmonyos:\n  min_sdk: 23\n  orientation: auto_rotation_landscape\n  permissions:\n    - MICROPHONE\n")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Harmonyos.MinSDK != 23 || cfg.Harmonyos.Orientation != "auto_rotation_landscape" {
		t.Fatalf("harmonyos = %+v", cfg.Harmonyos)
	}
	if len(cfg.Harmonyos.Permissions) != 1 || cfg.Harmonyos.Permissions[0] != "ohos.permission.MICROPHONE" {
		t.Fatalf("permissions = %v", cfg.Harmonyos.Permissions)
	}

	for _, minSDK := range []string{"20", "26"} {
		if _, err := load(t, "name: App\nharmonyos:\n  min_sdk: "+minSDK+"\n"); err != nil {
			t.Errorf("min_sdk %s: %v", minSDK, err)
		}
	}
	for _, orientation := range HarmonyOrientations {
		if _, err := load(t, "name: App\nharmonyos:\n  orientation: "+orientation+"\n"); err != nil {
			t.Errorf("orientation %s: %v", orientation, err)
		}
	}

	for _, tc := range []struct{ name, yaml, want string }{
		{"negative min_sdk", "name: App\nharmonyos:\n  min_sdk: -1\n", "harmonyos.min_sdk: -1 is below the HarmonyOS runtime floor 20"},
		{"min_sdk below runtime floor", "name: App\nharmonyos:\n  min_sdk: 19\n", "harmonyos.min_sdk: 19 is below the HarmonyOS runtime floor 20"},
		{"min_sdk above target sdk", "name: App\nharmonyos:\n  min_sdk: 27\n", "harmonyos.min_sdk: 27 exceeds the HarmonyOS target SDK 26"},
		{"uppercase orientation", "name: App\nharmonyos:\n  orientation: Landscape\n", `harmonyos.orientation: "Landscape" is not one of`},
		{"android orientation name", "name: App\nharmonyos:\n  orientation: sensorLandscape\n", `harmonyos.orientation: "sensorLandscape" is not one of`},
		{"resource ref orientation", "name: App\nharmonyos:\n  orientation: \"$string:app_orientation\"\n", `harmonyos.orientation: "$string:app_orientation" is not one of`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := load(t, tc.yaml); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Load err = %v, want substring %q", err, tc.want)
			}
		})
	}
}
