package router

import (
	"testing"

	"github.com/Bond00700070/tgsave/internal/config"
)

func TestRouter_KindMatch(t *testing.T) {
	r := New([]config.RouteConfig{
		{MatchKind: "youtube", Backend: "rclone-gdrive"},
		{MatchKind: "*", Backend: "local"},
	})
	if got := r.Resolve(Match{Kind: "youtube"}); got != "rclone-gdrive" {
		t.Errorf("got %q", got)
	}
	if got := r.Resolve(Match{Kind: "photo"}); got != "local" {
		t.Errorf("got %q", got)
	}
}

func TestRouter_ChatMatch(t *testing.T) {
	r := New([]config.RouteConfig{
		{MatchKind: "*", MatchChat: []int64{42}, Backend: "s3"},
		{MatchKind: "*", Backend: "local"},
	})
	if got := r.Resolve(Match{Kind: "photo", ChatID: 42}); got != "s3" {
		t.Errorf("expected s3, got %q", got)
	}
	if got := r.Resolve(Match{Kind: "photo", ChatID: 7}); got != "local" {
		t.Errorf("expected local, got %q", got)
	}
}

func TestRouter_HostGlob(t *testing.T) {
	r := New([]config.RouteConfig{
		{MatchKind: "youtube", MatchHost: "*.youtube.com", Backend: "yt"},
		{MatchKind: "youtube", MatchHost: "youtu.be", Backend: "yt-short"},
		{MatchKind: "*", Backend: "default"},
	})
	if got := r.Resolve(Match{Kind: "youtube", Host: "www.youtube.com"}); got != "yt" {
		t.Errorf("got %q", got)
	}
	if got := r.Resolve(Match{Kind: "youtube", Host: "youtu.be"}); got != "yt-short" {
		t.Errorf("got %q", got)
	}
	if got := r.Resolve(Match{Kind: "youtube", Host: "vimeo.com"}); got != "default" {
		t.Errorf("got %q", got)
	}
}

func TestRouter_FirstMatchWins(t *testing.T) {
	r := New([]config.RouteConfig{
		{MatchKind: "*", Backend: "first"},
		{MatchKind: "*", Backend: "second"},
	})
	if got := r.Resolve(Match{Kind: "photo"}); got != "first" {
		t.Errorf("got %q", got)
	}
}

func TestRouter_NoMatchReturnsEmpty(t *testing.T) {
	r := New([]config.RouteConfig{
		{MatchKind: "video", Backend: "x"},
	})
	if got := r.Resolve(Match{Kind: "photo"}); got != "" {
		t.Errorf("got %q", got)
	}
}

func TestRouter_EmptyChatRuleMatchesAny(t *testing.T) {
	r := New([]config.RouteConfig{
		{MatchKind: "*", Backend: "any"},
	})
	if got := r.Resolve(Match{Kind: "photo", ChatID: 0}); got != "any" {
		t.Errorf("got %q", got)
	}
	if got := r.Resolve(Match{Kind: "photo", ChatID: 1234}); got != "any" {
		t.Errorf("got %q", got)
	}
}
