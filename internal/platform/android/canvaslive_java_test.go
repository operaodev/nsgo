package android

import (
	"os/exec"
	"testing"
)

// TestCanvasLiveChangesStayHiddenJava checks on the JVM that a hidden canvas's live nodes, or those in a hidden view, send a screen reader no change, nor what changed meanwhile once they show again.
func TestCanvasLiveChangesStayHiddenJava(t *testing.T) {
	java, classes := compileCanvasText(t)
	if out, err := exec.CommandContext(t.Context(), java, "-Djava.awt.headless=true", "-cp", classes, "dev.oneo.nsgo.CanvasLiveCheck").CombinedOutput(); err != nil {
		t.Fatalf("CanvasLiveCheck: %v\n%s", err, out)
	}
}
