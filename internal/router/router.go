// Package router resolves a (kind, chatID, host) triple to a storage backend
// name based on the user's configured route rules.
package router

import (
	"path/filepath"

	"github.com/Bond00700070/tgsave/internal/config"
)

// Router resolves a backend name from a Match.
type Router struct {
	rules []config.RouteConfig
}

// New returns a Router. Rules are evaluated in order; first match wins.
func New(rules []config.RouteConfig) *Router {
	return &Router{rules: rules}
}

// Match describes the request being routed.
type Match struct {
	Kind   string // photo | video | document | youtube | http | magnet | ...
	ChatID int64
	Host   string // host of the URL, if any (e.g. "www.youtube.com")
}

// Resolve returns the backend name matching m, or "" if none match.
func (r *Router) Resolve(m Match) string {
	for _, rule := range r.rules {
		if !kindMatches(rule.MatchKind, m.Kind) {
			continue
		}
		if !chatMatches(rule.MatchChat, m.ChatID) {
			continue
		}
		if !hostMatches(rule.MatchHost, m.Host) {
			continue
		}
		return rule.Backend
	}
	return ""
}

func kindMatches(rule, kind string) bool {
	return rule == "" || rule == "*" || rule == kind
}

func chatMatches(rule []int64, chat int64) bool {
	if len(rule) == 0 {
		return true
	}
	for _, c := range rule {
		if c == chat {
			return true
		}
	}
	return false
}

func hostMatches(pattern, host string) bool {
	if pattern == "" || pattern == "*" {
		return true
	}
	if host == "" {
		return false
	}
	ok, err := filepath.Match(pattern, host)
	return err == nil && ok
}
