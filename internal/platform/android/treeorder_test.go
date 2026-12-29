package android

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

func TestTreeOrderCapabilityAndEnvironment(t *testing.T) {
	testhost.RequireSource(t)

	protoBytes, err := os.ReadFile(filepath.Join("java", "dev", "oneo", "nsgo", "Protocol.java"))
	if err != nil {
		t.Fatal(err)
	}
	proto := string(protoBytes)
	if m := regexp.MustCompile(`static final int CAP_TREE_ORDER = (\d+);`).FindStringSubmatch(proto); m == nil || m[1] != strconv.Itoa(capTreeOrder) {
		t.Fatalf("Protocol.java CAP_TREE_ORDER = %v, want %d", m, capTreeOrder)
	}
	if m := regexp.MustCompile(`static final int ITEM_TREE_ORDER = (\d+);`).FindStringSubmatch(proto); m == nil || m[1] != strconv.Itoa(int(driver.ItemTreeOrder)) {
		t.Fatalf("Protocol.java ITEM_TREE_ORDER = %v, want %d", m, driver.ItemTreeOrder)
	}

	viewBytes, err := os.ReadFile(filepath.Join("java", "dev", "oneo", "nsgo", "NsgoView.java"))
	if err != nil {
		t.Fatal(err)
	}
	view := string(viewBytes)
	for _, needle := range []string{
		"Protocol.CAP_TREE_ORDER",
		"case Protocol.ITEM_TREE_ORDER:",
		"Accessibility.treeOrderRanks(",
		"orderAccessibilityChildren(",
	} {
		if !strings.Contains(view, needle) {
			t.Errorf("NsgoView.java missing %q", needle)
		}
	}

	buildEnv := func(includeEighth bool, eighth byte) driver.Environment {
		var w writer
		writeBaseEnvironment(&w, "en-US")
		w.byte(1)
		for range 4 {
			w.str("")
		}
		w.byte(capExtendedMessages) // third
		w.flags(false)              // no display
		w.str("")                   // openedURL
		w.byte(0)                   // fourth
		w.byte(capWebSnapshot)      // fifth
		w.byte(0)                   // interfaceOrientation
		w.byte(0)                   // accessibility flags
		w.byte(0)                   // otherAudioPlaying
		w.byte(0)                   // sixth
		w.byte(0)                   // seventh
		w.byte(dynamicColorsNone)   // dynamicColors
		w.str("M/d/yy")             // shortDatePattern
		if includeEighth {
			w.byte(eighth)
		}
		r := reader{buf: w.buf}
		env, gotEighth := readEnvironmentEighth(&r)
		if includeEighth && gotEighth != eighth {
			t.Fatalf("readEnvironmentEighth eighth = %d, want %d", gotEighth, eighth)
		}
		return env
	}

	if env := buildEnv(false, 0); env.TreeOrder {
		t.Fatal("legacy runtime without eighth capability byte set TreeOrder = true")
	}
	if env := buildEnv(true, capClipboardWriteResult|capAccessibilityCurrent); env.TreeOrder {
		t.Fatal("runtime without capTreeOrder set TreeOrder = true")
	}
	if env := buildEnv(true, capClipboardWriteResult|capAccessibilityCurrent|capTreeOrder); !env.TreeOrder {
		t.Fatal("runtime with capTreeOrder left TreeOrder = false")
	}
}

func TestAccessibilityTreeOrderOnJVM(t *testing.T) {
	testhost.RequireSource(t)
	source, err := os.ReadFile(filepath.Join("java", "dev", "oneo", "nsgo", "NsgoView.java"))
	if err != nil {
		t.Fatal(err)
	}
	start := "private void orderAccessibilityChildren("
	_, rest, ok := strings.Cut(string(source), start)
	body, _, found := strings.Cut(rest, "\n    }\n")
	if !ok || !found {
		t.Fatalf("NsgoView has no %q", start)
	}
	method := "    " + start + body + "\n    }\n"

	runJava(t, "TreeOrderAccessCheck", `package dev.oneo.nsgo;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;

interface ViewParent {}

class View {
    final String tag;
    boolean visible = true;
    boolean included = true;
    int top, left;
    ViewGroup parent;

    View(String tag) { this.tag = tag; }
    ViewParent getParent() { return parent; }
    boolean includeForAccessibility() { return included; }
    void addChildrenForAccessibility(ArrayList<View> out) {}
}

class ViewGroup extends View implements ViewParent {
    final ArrayList<View> children = new ArrayList<>();

    ViewGroup(String tag) { super(tag); included = false; }

    void addView(View v) {
        if (v.parent != null) v.parent.children.remove(v);
        v.parent = this;
        children.add(v);
    }

    void addView(View v, int index) {
        if (v.parent != null) v.parent.children.remove(v);
        v.parent = this;
        if (index < 0) children.add(v);
        else children.add(index, v);
    }

    @Override
    void addChildrenForAccessibility(ArrayList<View> out) {
        // Simulates AOSP ViewGroup.addChildrenForAccessibility: sort visible
        // children spatially by (top, left) breaking ties by stacking index,
        // and recursively flatten !includeForAccessibility() ViewGroups.
        List<Integer> idxs = new ArrayList<>(children.size());
        for (int i = 0; i < children.size(); i++) idxs.add(i);
        idxs.sort(Comparator.comparingInt((Integer i) -> children.get(i).top)
                .thenComparingInt(i -> children.get(i).left)
                .thenComparingInt(i -> i));
        for (int idx : idxs) {
            View c = children.get(idx);
            if (!c.visible) continue;
            if (c.includeForAccessibility()) out.add(c);
            else c.addChildrenForAccessibility(out);
        }
    }
}

final class Node {
    final int id;
    final View view;
    final ArrayList<Node> kids = new ArrayList<>();
    int[] treeOrder;
    Node up;

    Node(int id, View view) {
        this.id = id;
        this.view = view;
    }
}

public final class TreeOrderAccessCheck {
    final HashMap<View, Node> byView = new HashMap<>();

`+method+`

    final class GroupStub extends ViewGroup {
        final Node node;
        GroupStub(String tag, int id) {
            super(tag);
            this.node = new Node(id, this);
            byView.put(this, this.node);
        }
        @Override
        void addChildrenForAccessibility(ArrayList<View> out) {
            orderAccessibilityChildren(this, node, out, super::addChildrenForAccessibility);
        }
    }

    Node insertLeaf(GroupStub parent, String tag, int id, int top, Node before) {
        View v = new View(tag);
        v.top = top;
        Node n = new Node(id, v);
        byView.put(v, n);
        attach(parent, n, before);
        return n;
    }

    void attach(GroupStub parent, Node n, Node before) {
        if (n.up != null) n.up.kids.remove(n);
        n.up = parent.node;
        int kIdx = before == null ? -1 : parent.node.kids.indexOf(before);
        if (kIdx >= 0) parent.node.kids.add(kIdx, n);
        else parent.node.kids.add(n);
        int vIdx = before == null ? -1 : parent.children.indexOf(before.view);
        parent.addView(n.view, vIdx);
    }

    static List<String> tags(List<View> views) {
        List<String> out = new ArrayList<>(views.size());
        for (View v : views) out.add(v.tag);
        return out;
    }

    static void check(String label, List<String> got, String... want) {
        List<String> w = Arrays.asList(want);
        if (!got.equals(w)) throw new AssertionError(label + ": got " + got + ", want " + w);
    }

    public static void main(String[] args) {
        // 1. Direct Accessibility.treeOrderRanks permutation checks.
        if (Accessibility.treeOrderRanks(new int[] {2, 1}, null) != null) throw new AssertionError("null order accepted");
        if (Accessibility.treeOrderRanks(new int[] {2, 1}, new int[0]) != null) throw new AssertionError("empty order accepted");
        if (Accessibility.treeOrderRanks(new int[] {2, 1}, new int[] {1}) != null) throw new AssertionError("short order accepted");
        if (Accessibility.treeOrderRanks(new int[] {2, 1}, new int[] {1, 1}) != null) throw new AssertionError("duplicate order accepted");
        if (Accessibility.treeOrderRanks(new int[] {2, 2}, new int[] {2, 1}) != null) throw new AssertionError("duplicate childIds accepted");
        if (Accessibility.treeOrderRanks(new int[] {2, 1}, new int[] {1, 3}) != null) throw new AssertionError("unknown id accepted");
        HashMap<Integer, Integer> valid = Accessibility.treeOrderRanks(new int[] {20, 10, 30}, new int[] {10, 30, 20});
        if (valid == null || valid.get(10) != 0 || valid.get(30) != 1 || valid.get(20) != 2) {
            throw new AssertionError("unexpected ranks: " + valid);
        }

        TreeOrderAccessCheck h = new TreeOrderAccessCheck();

        // 2. Overlapping & spatially inverted ZIndex siblings keep visual child list untouched while accessibility follows treeOrder.
        GroupStub box = h.new GroupStub("box", 1);
        View hostedField = new View("hosted-field");
        box.addView(hostedField); // leading non-Node hosted view (like InputField / GpuView)
        Node second = h.insertLeaf(box, "second", 20, 0, null);
        Node first = h.insertLeaf(box, "first", 10, 80, null); // stacked on top visually (index 2) and lower y, but first logically
        box.node.treeOrder = new int[] {10, 20};

        // Visual stacking order in ViewGroup is untouched: [hosted-field, second, first].
        check("visual stacking", tags(box.children), "hosted-field", "second", "first");

        ArrayList<View> out = new ArrayList<>();
        out.add(new View("prior-sibling"));
        box.addChildrenForAccessibility(out);
        check("z-index accessibility", tags(out), "prior-sibling", "hosted-field", "first", "second");

        // 3. Nested non-element wrapper container (!includeForAccessibility()) flattens grandchildren in tree order.
        GroupStub outer = h.new GroupStub("outer", 2);
        Node tail = h.insertLeaf(outer, "tail", 40, 0, null);
        GroupStub wrap = h.new GroupStub("wrap", 30); // included = false
        h.insertLeaf(wrap, "wrap-b", 32, 0, null);
        h.insertLeaf(wrap, "wrap-a", 31, 0, null);
        wrap.node.treeOrder = new int[] {31, 32};
        h.attach(outer, wrap.node, null); // stacked after tail visually
        outer.node.treeOrder = new int[] {30, 40};

        ArrayList<View> nestedOut = new ArrayList<>();
        outer.addChildrenForAccessibility(nestedOut);
        check("nested wrapper", tags(nestedOut), "wrap-a", "wrap-b", "tail");

        // 4. Stale treeOrder after inserting a new child falls back to super until next ItemTreeOrder.
        h.insertLeaf(outer, "added", 50, 0, null);
        ArrayList<View> staleOut = new ArrayList<>();
        outer.addChildrenForAccessibility(staleOut);
        check("stale fallback", tags(staleOut), "tail", "wrap-a", "wrap-b", "added");

        // 5. Recycled List Content cells + sticky header + hidden spare cell.
        GroupStub listContent = h.new GroupStub("content", 3);
        Node cell0 = h.insertLeaf(listContent, "row-3", 100, 120, null);
        Node cell1 = h.insertLeaf(listContent, "row-1", 101, 40, null);
        Node spare = h.insertLeaf(listContent, "spare", 102, 0, null);
        spare.view.visible = false; // DisplayNone spare pool cell stays in kids & treeOrder
        Node sticky = h.insertLeaf(listContent, "header-0", 103, 40, null); // overlaps row-1 visually at top=40
        listContent.node.treeOrder = new int[] {103, 101, 100, 102};

        ArrayList<View> listOut = new ArrayList<>();
        listContent.addChildrenForAccessibility(listOut);
        check("list recycled + sticky", tags(listOut), "header-0", "row-1", "row-3");

        // 6. Clearing treeOrder to null restores default order.
        box.node.treeOrder = null;
        ArrayList<View> clearedOut = new ArrayList<>();
        box.addChildrenForAccessibility(clearedOut);
        check("cleared reset", tags(clearedOut), "hosted-field", "second", "first");

        System.out.println("ok");
    }
}
`, "Protocol.java", "Accessibility.java")
}
