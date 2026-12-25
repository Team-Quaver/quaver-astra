//go:build linux && !android && (amd64 || arm64 || loong64)

package linux

import "testing"

// A web view's first navigation is taken only once WebKit's network process
// answered a question asked after it, and the navigations after it at once.
func TestUseAfterGrant(t *testing.T) {
	savedBackend, savedSession, savedManager, savedPolicy := theBackend, webkitWebViewGetNetworkSession, webkitNetworkSessionGetCookieManager, webkitCookieManagerGetAcceptPolicy
	savedRef, savedUnref, savedIgnore := gObjectRef, gObjectUnref, webkitPolicyDecisionIgnore
	t.Cleanup(func() {
		theBackend, webkitWebViewGetNetworkSession, webkitNetworkSessionGetCookieManager, webkitCookieManagerGetAcceptPolicy = savedBackend, savedSession, savedManager, savedPolicy
		gObjectRef, gObjectUnref, webkitPolicyDecisionIgnore = savedRef, savedUnref, savedIgnore
	})
	const web, session, manager, decision = 10, 20, 30, 40
	var asked []ptr
	refs := 0
	webkitWebViewGetNetworkSession = func(v ptr) ptr {
		if v != web {
			t.Errorf("the network session of %d", v)
		}
		return session
	}
	webkitNetworkSessionGetCookieManager = func(s ptr) ptr {
		if s != session {
			t.Errorf("the cookie manager of %d", s)
		}
		return manager
	}
	webkitCookieManagerGetAcceptPolicy = func(m, cancellable, cb, data ptr) {
		if m != manager {
			t.Errorf("asked the cookie manager %d", m)
		}
		asked = append(asked, data)
	}
	gObjectRef = func(p ptr) ptr { refs++; return p }
	gObjectUnref = func(ptr) { refs-- }
	ignored := 0
	webkitPolicyDecisionIgnore = func(ptr) { ignored++ }
	answer := func() {
		t.Helper()
		if len(asked) == 0 {
			t.Fatal("the network process was not asked")
		}
		fn := pending.take(asked[0])
		asked = asked[1:]
		fn(manager, 0)
	}

	w := &window{id: 1, web: web, grantPending: true}
	theBackend = &Backend{windows: map[int]*window{1: w}}
	used := 0
	use := func() { used++ }

	if !w.useAfterGrant(decision, use) || used != 0 || refs != 1 {
		t.Fatalf("the first navigation: waits, used %d times, %d refs", used, refs)
	}
	answer()
	if used != 1 || refs != 0 || w.grantPending {
		t.Fatalf("after the answer: used %d times, %d refs, still pending %v", used, refs, w.grantPending)
	}
	if w.useAfterGrant(decision, use) || len(asked) != 0 {
		t.Fatal("a later navigation waits")
	}

	// A window closed meanwhile ignores the navigation.
	w.grantPending = true
	w.useAfterGrant(decision, use)
	delete(theBackend.windows, 1)
	answer()
	if used != 1 || ignored != 1 || refs != 0 {
		t.Fatalf("closed window: used %d times, ignored %d, %d refs", used, ignored, refs)
	}
}
