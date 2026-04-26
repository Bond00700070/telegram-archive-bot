// Package pipeline turns Telegram updates into stored files. It glues the
// auth, router, storage, and downloader subsystems together and is the main
// thing main.go cares about.
package pipeline

import (
	"context"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/Bond00700070/tgsave/internal/auth"
	"github.com/Bond00700070/tgsave/internal/bot"
	"github.com/Bond00700070/tgsave/internal/downloaders"
	"github.com/Bond00700070/tgsave/internal/router"
	"github.com/Bond00700070/tgsave/internal/storage"
)

// Pipeline orchestrates all the subsystems.
type Pipeline struct {
	Backends   map[string]storage.Backend
	Router     *router.Router
	Allowlist  *auth.Allowlist
	Downloader *downloaders.Manager
	TG         bot.Telegram
	HTTP       *http.Client
	Logger     *log.Logger
}

// New is a small constructor with sensible defaults.
func New(
	backends map[string]storage.Backend,
	rt *router.Router,
	al *auth.Allowlist,
	dl *downloaders.Manager,
	tg bot.Telegram,
) *Pipeline {
	return &Pipeline{
		Backends:   backends,
		Router:     rt,
		Allowlist:  al,
		Downloader: dl,
		TG:         tg,
		HTTP:       &http.Client{Timeout: 30 * time.Minute},
		Logger:     log.Default(),
	}
}

// Handle is called once per Telegram update.
func (p *Pipeline) Handle(ctx context.Context, upd tgbotapi.Update) {
	msg := upd.Message
	if msg == nil {
		msg = upd.ChannelPost
	}
	if msg == nil {
		return
	}
	if msg.From != nil && !p.Allowlist.Allowed(msg.From.ID) {
		p.Logger.Printf("denied user %d in chat %d", msg.From.ID, msg.Chat.ID)
		_ = p.TG.SendMessage(msg.Chat.ID, "You are not authorised to use this bot.")
		return
	}

	if err := p.handleMessage(ctx, msg); err != nil {
		p.Logger.Printf("handle error: %v", err)
		_ = p.TG.SendMessage(msg.Chat.ID, "Save failed: "+err.Error())
	}
}

// handleMessage selects the right path: media file vs URL vs nothing.
func (p *Pipeline) handleMessage(ctx context.Context, msg *tgbotapi.Message) error {
	media := classifyMedia(msg)
	if media != nil {
		return p.saveTelegramMedia(ctx, msg, media)
	}
	for _, link := range extractLinks(msg) {
		if err := p.saveURL(ctx, msg, link); err != nil {
			return err
		}
	}
	return nil
}

// telegramMedia is the canonical info we need to fetch a Telegram-hosted file.
type telegramMedia struct {
	Kind     string
	FileID   string
	FileName string
	MIME     string
}

func classifyMedia(msg *tgbotapi.Message) *telegramMedia {
	switch {
	case msg.Document != nil:
		d := msg.Document
		return &telegramMedia{Kind: "document", FileID: d.FileID, FileName: d.FileName, MIME: d.MimeType}
	case msg.Video != nil:
		v := msg.Video
		return &telegramMedia{Kind: "video", FileID: v.FileID, FileName: v.FileName, MIME: v.MimeType}
	case msg.Audio != nil:
		a := msg.Audio
		return &telegramMedia{Kind: "audio", FileID: a.FileID, FileName: a.FileName, MIME: a.MimeType}
	case msg.Voice != nil:
		v := msg.Voice
		return &telegramMedia{Kind: "voice", FileID: v.FileID, MIME: v.MimeType}
	case msg.Animation != nil:
		a := msg.Animation
		return &telegramMedia{Kind: "animation", FileID: a.FileID, FileName: a.FileName, MIME: a.MimeType}
	case msg.VideoNote != nil:
		return &telegramMedia{Kind: "video_note", FileID: msg.VideoNote.FileID, MIME: "video/mp4"}
	case len(msg.Photo) > 0:
		// Highest-res variant is the last one.
		ph := msg.Photo[len(msg.Photo)-1]
		return &telegramMedia{Kind: "photo", FileID: ph.FileID, MIME: "image/jpeg"}
	}
	return nil
}

var urlRe = regexp.MustCompile(`(?i)\b(?:https?://[^\s]+|magnet:\?[^\s]+)`)

func extractLinks(msg *tgbotapi.Message) []string {
	if msg.Text == "" && msg.Caption == "" {
		return nil
	}
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	matches := urlRe.FindAllString(text, -1)
	// Strip trailing punctuation that often clings to URLs.
	cleaned := make([]string, 0, len(matches))
	for _, m := range matches {
		m = strings.TrimRight(m, ".,)]>;:!?")
		cleaned = append(cleaned, m)
	}
	return cleaned
}

func (p *Pipeline) saveTelegramMedia(ctx context.Context, msg *tgbotapi.Message, m *telegramMedia) error {
	link, err := p.TG.GetFileURL(m.FileID)
	if err != nil {
		return fmt.Errorf("get file url: %w", err)
	}
	backendName := p.Router.Resolve(router.Match{Kind: m.Kind, ChatID: msg.Chat.ID})
	if backendName == "" {
		return fmt.Errorf("no route for kind=%s chat=%d", m.Kind, msg.Chat.ID)
	}
	be, ok := p.Backends[backendName]
	if !ok {
		return fmt.Errorf("unknown backend %q", backendName)
	}
	key := buildKey(msg, m, link)
	if err := p.streamHTTP(ctx, link, be, key, m.MIME); err != nil {
		return err
	}
	p.Logger.Printf("saved %s/%s -> %s:%s", m.Kind, key, be.Name(), key)
	return p.TG.SendMessage(msg.Chat.ID, fmt.Sprintf("saved → %s:%s", be.Name(), key))
}

func (p *Pipeline) saveURL(ctx context.Context, msg *tgbotapi.Message, link string) error {
	kind, host, err := downloaders.Detect(link)
	if err != nil {
		return fmt.Errorf("classify %s: %w", link, err)
	}
	backendName := p.Router.Resolve(router.Match{Kind: string(kind), ChatID: msg.Chat.ID, Host: host})
	if backendName == "" {
		return fmt.Errorf("no route for kind=%s host=%s chat=%d", kind, host, msg.Chat.ID)
	}
	be, ok := p.Backends[backendName]
	if !ok {
		return fmt.Errorf("unknown backend %q", backendName)
	}
	res, err := p.Downloader.Download(ctx, link, downloaders.Kind(kind))
	if err != nil {
		return err
	}
	defer os.RemoveAll(filepath.Dir(res.Path))

	f, err := os.Open(res.Path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, _ := f.Stat()
	key := filepath.Join(timeDir(msg), kindDir(string(kind)), res.Name)
	ct := mime.TypeByExtension(filepath.Ext(res.Name))
	if err := be.Put(ctx, key, f, st.Size(), ct); err != nil {
		return err
	}
	p.Logger.Printf("downloaded %s -> %s:%s (%d bytes)", link, be.Name(), key, st.Size())
	return p.TG.SendMessage(msg.Chat.ID, fmt.Sprintf("saved → %s:%s", be.Name(), key))
}

func (p *Pipeline) streamHTTP(ctx context.Context, link string, be storage.Backend, key, mimeType string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return err
	}
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return fmt.Errorf("GET %s: %s: %s", link, resp.Status, strings.TrimSpace(string(body)))
	}
	if mimeType == "" {
		mimeType = resp.Header.Get("Content-Type")
	}
	return be.Put(ctx, key, resp.Body, resp.ContentLength, mimeType)
}

// buildKey produces an opaque storage key like:
//
//	chat-<id>/2025-04-25/<filename or fileid+ext>
func buildKey(msg *tgbotapi.Message, m *telegramMedia, fileURL string) string {
	dir := timeDir(msg)
	name := m.FileName
	if name == "" {
		ext := guessExt(m.MIME, fileURL)
		// File IDs are long opaque strings; truncate to keep keys readable.
		short := m.FileID
		if len(short) > 32 {
			short = short[:32]
		}
		name = m.Kind + "-" + short + ext
	}
	return filepath.Join(fmt.Sprintf("chat-%d", msg.Chat.ID), dir, name)
}

func timeDir(msg *tgbotapi.Message) string {
	t := msg.Time()
	if t.IsZero() {
		t = time.Now()
	}
	return t.UTC().Format("2006-01-02")
}

func kindDir(kind string) string {
	if kind == "" {
		return "url"
	}
	return kind
}

func guessExt(mimeType, fileURL string) string {
	if mimeType != "" {
		exts, _ := mime.ExtensionsByType(mimeType)
		if len(exts) > 0 {
			return exts[0]
		}
	}
	if u, err := url.Parse(fileURL); err == nil {
		if e := filepath.Ext(u.Path); e != "" {
			return e
		}
	}
	return ".bin"
}
