// Package auth implements the user-id allow list for tgsave.
package auth

// Allowlist permits a fixed set of Telegram user IDs.
type Allowlist struct {
	allowed map[int64]struct{}
}

// New returns an Allowlist over the given user IDs.
func New(userIDs []int64) *Allowlist {
	m := make(map[int64]struct{}, len(userIDs))
	for _, u := range userIDs {
		m[u] = struct{}{}
	}
	return &Allowlist{allowed: m}
}

// Allowed reports whether the given user is permitted.
func (a *Allowlist) Allowed(userID int64) bool {
	if a == nil || len(a.allowed) == 0 {
		return false
	}
	_, ok := a.allowed[userID]
	return ok
}
