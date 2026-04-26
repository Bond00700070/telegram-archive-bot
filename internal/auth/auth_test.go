package auth

import "testing"

func TestAllowlist(t *testing.T) {
	a := New([]int64{1, 2, 3})
	for _, id := range []int64{1, 2, 3} {
		if !a.Allowed(id) {
			t.Errorf("expected %d allowed", id)
		}
	}
	for _, id := range []int64{0, 4, 99} {
		if a.Allowed(id) {
			t.Errorf("expected %d denied", id)
		}
	}
}

func TestAllowlist_EmptyDeniesAll(t *testing.T) {
	a := New(nil)
	if a.Allowed(1) {
		t.Errorf("empty allow list must deny")
	}
}

func TestAllowlist_NilReceiverDeniesAll(t *testing.T) {
	var a *Allowlist
	if a.Allowed(1) {
		t.Errorf("nil receiver must deny")
	}
}
