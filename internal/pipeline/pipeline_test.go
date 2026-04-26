package pipeline

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"

	"github.com/Bond00700070/tgsave/internal/auth"
	"github.com/Bond00700070/tgsave/internal/config"
	"github.com/Bond00700070/tgsave/internal/downloaders"
	"github.com/Bond00700070/tgsave/internal/router"
	"github.com/Bond00700070/tgsave/internal/storage"
)

// fakeTG implements bot.Telegram.
type fakeTG struct {
	mu       sync.Mutex
	url      string
	urlErr   error
	messages []sentMsg
}

type sentMsg struct {
	chat int64
	text string
}

func (f *fakeTG) GetFileURL(_ string) (string, error) { return f.url, f.urlErr }
func (f *fakeTG) SendMessage(chat int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.messages = append(f.messages, sentMsg{chat: chat, text: text})
	return nil
}

// memBackend is an in-memory storage.Backend for tests.
type memBackend struct {
	mu      sync.Mutex
	name    string
	objects map[string][]byte
}

func newMem(name string) *memBackend {
	return &memBackend{name: name, objects: map[string][]byte{}}
}

var _ storage.Backend = (*memBackend)(nil)

func (m *memBackend) Name() string { return m.name }
func (m *memBackend) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	buf, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.objects[key] = buf
	return nil
}

func TestPipeline_DeniesNonAllowedUser(t *testing.T) {
	tg := &fakeTG{}
	mem := newMem("local")
	p := buildTestPipeline(t, tg, mem, []config.RouteConfig{{MatchKind: "*", Backend: "local"}})

	upd := tgbotapi.Update{Message: &tgbotapi.Message{
		MessageID: 1,
		From:      &tgbotapi.User{ID: 999},
		Chat:      &tgbotapi.Chat{ID: 5},
		Text:      "hello",
	}}
	p.Handle(context.Background(), upd)

	if len(tg.messages) != 1 || !strings.Contains(tg.messages[0].text, "not authorised") {
		t.Fatalf("expected denial message, got %+v", tg.messages)
	}
	if len(mem.objects) != 0 {
		t.Fatalf("nothing should have been saved")
	}
}

func TestPipeline_SavesPhotoFromAllowedUser(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte("JPEGBYTES"))
	}))
	defer srv.Close()

	tg := &fakeTG{url: srv.URL + "/file/bot/x.jpg"}
	mem := newMem("local")
	p := buildTestPipeline(t, tg, mem, []config.RouteConfig{
		{MatchKind: "photo", Backend: "local"},
		{MatchKind: "*", Backend: "local"},
	})

	upd := tgbotapi.Update{Message: &tgbotapi.Message{
		MessageID: 1,
		Date:      0,
		From:      &tgbotapi.User{ID: 1},
		Chat:      &tgbotapi.Chat{ID: 42},
		Photo: []tgbotapi.PhotoSize{
			{FileID: "AgADtinyAA", Width: 90, Height: 120},
			{FileID: "AgADbiggerAA", Width: 1280, Height: 720},
		},
	}}
	p.Handle(context.Background(), upd)

	if len(mem.objects) != 1 {
		t.Fatalf("expected 1 object stored, got %d", len(mem.objects))
	}
	for k, v := range mem.objects {
		if !strings.HasPrefix(k, "chat-42/") {
			t.Fatalf("key prefix wrong: %s", k)
		}
		if string(v) != "JPEGBYTES" {
			t.Fatalf("body: %q", v)
		}
	}
	if len(tg.messages) != 1 || !strings.Contains(tg.messages[0].text, "saved → local") {
		t.Fatalf("ack missing: %+v", tg.messages)
	}
}

func TestPipeline_SavesDocumentUsingFileName(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("PDF DATA"))
	}))
	defer srv.Close()

	tg := &fakeTG{url: srv.URL + "/file"}
	mem := newMem("local")
	p := buildTestPipeline(t, tg, mem, []config.RouteConfig{{MatchKind: "*", Backend: "local"}})

	upd := tgbotapi.Update{Message: &tgbotapi.Message{
		MessageID: 1,
		From:      &tgbotapi.User{ID: 1},
		Chat:      &tgbotapi.Chat{ID: 7},
		Document: &tgbotapi.Document{
			FileID:   "DOCID",
			FileName: "report.pdf",
			MimeType: "application/pdf",
		},
	}}
	p.Handle(context.Background(), upd)
	if len(mem.objects) != 1 {
		t.Fatalf("expected 1 object, got %d", len(mem.objects))
	}
	for k := range mem.objects {
		if !strings.HasSuffix(k, "/report.pdf") {
			t.Fatalf("expected key to end with report.pdf: %s", k)
		}
	}
}

func TestPipeline_NoRouteIsAnError(t *testing.T) {
	tg := &fakeTG{url: "http://example.com/x"}
	mem := newMem("local")
	p := buildTestPipeline(t, tg, mem, []config.RouteConfig{
		{MatchKind: "video", Backend: "local"},
	})

	upd := tgbotapi.Update{Message: &tgbotapi.Message{
		MessageID: 1,
		From:      &tgbotapi.User{ID: 1},
		Chat:      &tgbotapi.Chat{ID: 42},
		Photo:     []tgbotapi.PhotoSize{{FileID: "AgID", Width: 800, Height: 600}},
	}}
	p.Handle(context.Background(), upd)
	if len(tg.messages) != 1 || !strings.Contains(tg.messages[0].text, "no route") {
		t.Fatalf("expected no-route error, got %+v", tg.messages)
	}
}

func TestPipeline_ChatIDRoutingWins(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("X"))
	}))
	defer srv.Close()

	tg := &fakeTG{url: srv.URL + "/f"}
	special := newMem("s3")
	defaultBE := newMem("local")

	rt := router.New([]config.RouteConfig{
		{MatchKind: "*", MatchChat: []int64{777}, Backend: "s3"},
		{MatchKind: "*", Backend: "local"},
	})
	dl := downloaders.New("yt-dlp", "aria2c", t.TempDir())
	p := New(map[string]storage.Backend{"s3": special, "local": defaultBE},
		rt, auth.New([]int64{1}), dl, tg)

	// Photo in chat 777 should go to s3.
	upd := tgbotapi.Update{Message: &tgbotapi.Message{
		MessageID: 1, From: &tgbotapi.User{ID: 1}, Chat: &tgbotapi.Chat{ID: 777},
		Photo: []tgbotapi.PhotoSize{{FileID: "X", Width: 1, Height: 1}},
	}}
	p.Handle(context.Background(), upd)
	if len(special.objects) != 1 || len(defaultBE.objects) != 0 {
		t.Fatalf("expected s3-only write, got s3=%d local=%d", len(special.objects), len(defaultBE.objects))
	}

	// Photo in chat 999 should fall through to local.
	upd2 := tgbotapi.Update{Message: &tgbotapi.Message{
		MessageID: 2, From: &tgbotapi.User{ID: 1}, Chat: &tgbotapi.Chat{ID: 999},
		Photo: []tgbotapi.PhotoSize{{FileID: "Y", Width: 1, Height: 1}},
	}}
	p.Handle(context.Background(), upd2)
	if len(defaultBE.objects) != 1 {
		t.Fatalf("expected local fallthrough, got %d", len(defaultBE.objects))
	}
}

func TestExtractLinks(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"Hello! https://example.com/x.mp4 ok", []string{"https://example.com/x.mp4"}},
		{"check this https://www.youtube.com/watch?v=abc, please", []string{"https://www.youtube.com/watch?v=abc"}},
		{"magnet:?xt=urn:btih:deadbeef and another", []string{"magnet:?xt=urn:btih:deadbeef"}},
		{"no urls here", nil},
	}
	for _, c := range cases {
		msg := &tgbotapi.Message{Text: c.text}
		got := extractLinks(msg)
		if len(got) != len(c.want) {
			t.Fatalf("text=%q got %v want %v", c.text, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Fatalf("text=%q: got %q want %q", c.text, got[i], c.want[i])
			}
		}
	}
}

func TestClassifyMedia(t *testing.T) {
	cases := []struct {
		name string
		msg  *tgbotapi.Message
		kind string
	}{
		{"photo", &tgbotapi.Message{Photo: []tgbotapi.PhotoSize{{FileID: "p"}}}, "photo"},
		{"video", &tgbotapi.Message{Video: &tgbotapi.Video{FileID: "v"}}, "video"},
		{"document", &tgbotapi.Message{Document: &tgbotapi.Document{FileID: "d"}}, "document"},
		{"voice", &tgbotapi.Message{Voice: &tgbotapi.Voice{FileID: "x"}}, "voice"},
		{"animation", &tgbotapi.Message{Animation: &tgbotapi.Animation{FileID: "a"}}, "animation"},
		{"video_note", &tgbotapi.Message{VideoNote: &tgbotapi.VideoNote{FileID: "vn"}}, "video_note"},
		{"audio", &tgbotapi.Message{Audio: &tgbotapi.Audio{FileID: "ad"}}, "audio"},
		{"text-only", &tgbotapi.Message{Text: "hi"}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := classifyMedia(c.msg)
			if c.kind == "" {
				if m != nil {
					t.Fatalf("expected nil")
				}
				return
			}
			if m == nil || m.Kind != c.kind {
				t.Fatalf("got %+v", m)
			}
		})
	}
}

// --- helpers ---------------------------------------------------------------

func buildTestPipeline(t *testing.T, tg *fakeTG, mem *memBackend, rules []config.RouteConfig) *Pipeline {
	t.Helper()
	rt := router.New(rules)
	al := auth.New([]int64{1, 2})
	dl := downloaders.New("yt-dlp", "aria2c", t.TempDir())
	backends := map[string]storage.Backend{mem.Name(): mem}
	p := New(backends, rt, al, dl, tg)
	return p
}
