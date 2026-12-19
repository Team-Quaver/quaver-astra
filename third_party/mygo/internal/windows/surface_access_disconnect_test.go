//go:build windows && (amd64 || arm64)

package windows

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
	"weak"

	"github.com/egoist/mygo/internal/platform"
)

func TestUIADisconnectReleasesSubtree(t *testing.T) {
	uiaOnce.Do(initUIA)
	saved := listening
	listening = func() bool { return false }
	t.Cleanup(func() { listening = saved })

	setup := func() (
		tree *uiaTree,
		held *uiaElement,
		parentWeak, siblingWeak, childWeak, leafWeak weak.Pointer[uiaElement],
		valueWeak weak.Pointer[byte],
		runesWeak weak.Pointer[rune],
	) {
		tree = &uiaTree{nodes: map[uint64]*uiaElement{}}
		tree.root = newUIAElement(tree)
		tree.root.root = true

		// Heap-allocate the payload so weak.Make observes GC instead of .rodata.
		val := strings.Repeat("origo ", 256)
		keptNode := platform.AccessNode{ID: 10, Parent: -1, Role: platform.RoleGroup, Label: "origo kept"}
		tree.update(&platform.AccessTree{
			Nodes: []platform.AccessNode{
				keptNode,
				{ID: 1, Parent: -1, Role: platform.RoleGroup, Label: "origo container"},
				{ID: 2, Parent: 1, Role: platform.RoleTextField, Label: "origo retained", Value: val},
				{ID: 3, Parent: 1, Role: platform.RoleGroup, Label: "mensorigo sibling"},
				{ID: 4, Parent: 2, Role: platform.RoleText, Label: "origo child"},
				{ID: 5, Parent: 3, Role: platform.RoleText, Label: "mensorigo leaf"},
			},
		})

		held = tree.nodes[2]
		if len(held.children) != 1 || held.children[0].n.ID != 4 {
			t.Fatalf("held element children = %d, want direct child 4", len(held.children))
		}
		held.runes()

		// A second non-matching tree update exercises held.oldChildren backing storage.
		tree.update(&platform.AccessTree{
			Nodes: []platform.AccessNode{
				keptNode,
				{ID: 1, Parent: -1, Role: platform.RoleGroup, Label: "origo container"},
				{ID: 2, Parent: 1, Role: platform.RoleTextField, Label: "origo retained", Value: val},
				{ID: 3, Parent: 1, Role: platform.RoleGroup, Label: "mensorigo sibling"},
				{ID: 4, Parent: 2, Role: platform.RoleText, Label: "origo child"},
				{ID: 5, Parent: 3, Role: platform.RoleText, Label: "mensorigo leaf"},
				{ID: 6, Parent: 0, Role: platform.RoleText, Label: "origo extra"},
			},
		})

		// Simulate a COM/UIA client keeping one reference across unmount.
		held.addRef()

		parentWeak = weak.Make(tree.nodes[1])
		siblingWeak = weak.Make(tree.nodes[3])
		childWeak = weak.Make(tree.nodes[4])
		leafWeak = weak.Make(tree.nodes[5])
		valueWeak = weak.Make(unsafe.StringData(held.n.Value))
		runesWeak = weak.Make(&held.textRunes[0])

		// Unmount the subtree while keeping node 10 in the live tree.
		tree.update(&platform.AccessTree{Nodes: []platform.AccessNode{keptNode}})
		return tree, held, parentWeak, siblingWeak, childWeak, leafWeak, valueWeak, runesWeak
	}

	tree, held, parentWeak, siblingWeak, childWeak, leafWeak, valueWeak, runesWeak := setup()
	t.Cleanup(func() {
		if uiaElements[held] {
			held.release()
		}
		if live := tree.nodes[10]; live != nil {
			live.disconnect()
		}
		tree.root.disconnect()
	})

	runtime.GC()
	runtime.GC()

	if parentWeak.Value() != nil {
		t.Error("disconnected child retained its unmounted parent")
	}
	if siblingWeak.Value() != nil {
		t.Error("disconnected child retained an unmounted sibling subtree")
	}
	if childWeak.Value() != nil {
		t.Error("disconnected element retained its own child slice")
	}
	if leafWeak.Value() != nil {
		t.Error("disconnected subtree retained a descendant leaf")
	}
	if valueWeak.Value() != nil {
		t.Error("disconnected element retained its AccessNode.Value string")
	}
	if runesWeak.Value() != nil {
		t.Error("disconnected element retained its cached textRunes slice")
	}
	if !held.dead || held.tree != nil || held.parent != nil || held.children != nil || held.oldChildren != nil || held.runesOf != "" {
		t.Errorf("disconnected element still holds references: dead=%v tree=%v parent=%v children=%d oldChildren=%d runesOf=%q",
			held.dead, held.tree != nil, held.parent != nil, len(held.children), len(held.oldChildren), held.runesOf)
	}
	live := tree.nodes[10]
	if live == nil || live.dead || live.tree != tree || !uiaElements[live] {
		t.Fatalf("remaining element affected by unmount: live=%v dead=%v sameTree=%v tracked=%v",
			live != nil, live != nil && live.dead, live != nil && live.tree == tree, live != nil && uiaElements[live])
	}
	if !uiaElements[held] {
		t.Error("COM-held element was removed from uiaElements before its final release")
	}
	held.release()
	if uiaElements[held] {
		t.Error("disconnected element remained in uiaElements after its final release")
	}
}
