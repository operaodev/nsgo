package android

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestModalHidesWhatItCoversJava runs NsgoView's coverAccessibility on a JVM over stand-ins of Android's views, with a sheet the page opens over the dialog.
func TestModalHidesWhatItCoversJava(t *testing.T) {
	testhost.RequireSource(t)
	source, err := os.ReadFile(filepath.Join("java", "dev", "oneo", "nsgo", "NsgoView.java"))
	if err != nil {
		t.Fatal(err)
	}
	var methods strings.Builder
	for _, start := range []string{"private void coverAccessibility() {", "private void importance(Node n) {", "private static boolean isAbove(View view, View modal) {"} {
		_, rest, ok := strings.Cut(string(source), start)
		body, _, found := strings.Cut(rest, "\n    }\n")
		if !ok || !found {
			t.Fatalf("NsgoView has no %q", start)
		}
		methods.WriteString("    " + start + body + "\n    }\n")
	}
	runJava(t, "ModalAccessCheck", `package dev.oneo.nsgo;
import java.util.ArrayList;
import java.util.HashMap;
class View {
    static final int IMPORTANT_FOR_ACCESSIBILITY_AUTO = 0, IMPORTANT_FOR_ACCESSIBILITY_YES = 1, IMPORTANT_FOR_ACCESSIBILITY_NO = 2, IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS = 4;
    int importance;
    int getImportantForAccessibility() { return importance; }
    ViewGroup parent;
    void setImportantForAccessibility(int i) { importance = i; }
    ViewGroup getParent() { return parent; }
}
class ViewGroup extends View {
    final ArrayList<View> kids = new ArrayList<>();
    View getChildAt(int i) { return kids.get(i); }
    int indexOfChild(View v) { return kids.indexOf(v); }
}
final class CanvasStub { boolean hidden; void setAccessibilityHidden(boolean h) { hidden = h; } }
final class Protocol { static final int ACCESSIBLE_NO = 2, ACCESSIBLE_YES = 1, CURRENT_NONE = 0, CURRENT_PAGE = 2; }
final class Node {
    int id, accessibleMode, current;
    boolean hidden, accessCovered;
    CanvasStub canvas;
    ViewGroup view = new ViewGroup();
    View accessible() { return view; }
}
public final class ModalAccessCheck extends ViewGroup {
    final HashMap<View, Node> byView = new HashMap<>();
    final HashMap<Integer, Node> nodes = new HashMap<>();
    ArrayList<Node> accessCovers = new ArrayList<>();
    final ArrayList<View> batchShown = new ArrayList<>();
    View modal;
    View newestModal() { return modal; }
`+methods.String()+`
    Node add(int id, ViewGroup parent) {
        Node n = new Node();
        n.id = id;
        n.view.parent = parent;
        parent.kids.add(n.view);
        byView.put(n.view, n);
        nodes.put(id, n);
        return n;
    }
    static void check(String when, Node n, int want) {
        if (n.view.importance != want) throw new AssertionError(when + ": node " + n.id + " has importance " + n.view.importance + ", want " + want);
    }
    public static void main(String[] args) {
        ModalAccessCheck s = new ModalAccessCheck();
        Node root = s.add(1, s), page = s.add(2, root.view), label = s.add(3, root.view), holder = s.add(4, root.view), sheet = s.add(5, root.view), inSheet = s.add(8, sheet.view);
        Node beside = s.add(6, holder.view), modal = s.add(7, holder.view);
        label.accessibleMode = Protocol.ACCESSIBLE_YES;
        s.importance(label);
        s.modal = modal.view;
        s.coverAccessibility();
        for (Node n : new Node[] {page, label, beside}) check("open", n, 4);
        for (Node n : new Node[] {root, holder, modal, sheet, inSheet}) check("open", n, 0);
        if (!s.batchShown.isEmpty()) throw new AssertionError("opening a modal shows views again");
        for (Node n : new Node[] {page, label, beside, sheet, inSheet}) {
            if (isAbove(n.view, modal.view) == n.accessCovered && n != inSheet || inSheet.accessCovered) throw new AssertionError("node " + n.id + " is above the modal and covered, or neither");
        }
        s.modal = null;
        s.coverAccessibility();
        check("closed", page, 0);
        check("closed", label, 1);
        check("closed", beside, 0);
        for (Node n : new Node[] {page, label, beside}) if (!s.batchShown.contains(n.view)) throw new AssertionError("closing the modal does not show node " + n.id + " again");
        System.out.println("ok");
    }
}
`)
}
