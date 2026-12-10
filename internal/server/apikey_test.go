package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-voice/internal/config"
	"github.com/abjelosevic88/pocket-homelab-voice/internal/store"
)

// fakePocketAI is Pocket Core (links on) and Pocket AI in one: background
// requests are refused with api_key_required until hasKey is set.
type fakePocketAI struct {
	mu         sync.Mutex
	hasKey     bool
	background []bool // the background flag of each /inference call
}

const fakeSetup = "https://ai.test/settings/app-defaults#api-key"

func (f *fakePocketAI) calls() []bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]bool(nil), f.background...)
}

func (f *fakePocketAI) setKey(v bool) {
	f.mu.Lock()
	f.hasKey = v
	f.mu.Unlock()
}

func newPocketAIApp(t *testing.T) (*app, *fakePocketAI) {
	t.Helper()
	f := &fakePocketAI{}
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f.mu.Lock()
		hasKey := f.hasKey
		f.mu.Unlock()
		switch r.URL.Path {
		case "/api/v1/links/status":
			_ = json.NewEncoder(w).Encode([]core.LinkState{{App: "ai", Scope: core.InferenceScope, State: "on", On: true}})
		case "/api/v1/links/token":
			_ = json.NewEncoder(w).Encode(core.LinkToken{AccessToken: "tok", ExpiresIn: 60, App: "ai", URL: srv.URL})
		case "/api/v1/inference/models":
			_ = json.NewEncoder(w).Encode(map[string]any{"models": []any{}, "api_key": hasKey, "setup_url": fakeSetup})
		case "/api/v1/inference":
			var in core.InferenceRequest
			raw, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(raw, &in)
			f.mu.Lock()
			f.background = append(f.background, in.Background)
			f.mu.Unlock()
			if in.Background && !hasKey {
				w.WriteHeader(http.StatusForbidden)
				_ = json.NewEncoder(w).Encode(map[string]string{"error": "Add an API key in Pocket AI.", "code": "api_key_required", "setup_url": fakeSetup})
				return
			}
			text := `{"title":"Ladder for the garden","summary":"","text":"Buy a ladder.","kind":"todo","tags":[],"actions":[]}`
			if strings.Contains(in.Prompt, "The meeting:") {
				text = `{"speakers":[]}`
			}
			_ = json.NewEncoder(w).Encode(core.InferenceReply{Text: text})
		default:
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(srv.Close)
	return newApp(t, func(c *config.Config) { c.CoreURL = srv.URL }), f
}

func doneMemo(t *testing.T, a *app, uid int64, words string) *store.Memo {
	t.Helper()
	m := &store.Memo{Title: "Memo", RecordedAt: time.Now().UTC().Format(time.RFC3339Nano), DurationMS: 5000, Status: "done", Transcript: words}
	if err := a.st.CreateMemo(context.Background(), uid, m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Tidying a new memo is the app's own work: it is marked background, and
// without an API key in Pocket AI the memo stays untidied (not failed) with a
// notice; the person's Tidy button still works (unmarked), and once a key is
// there automatic tidying works again and the notice goes.
func TestAutomaticTidyNeedsAPIKey(t *testing.T) {
	a, f := newPocketAIApp(t)
	ctx := context.Background()
	uid := a.ids["Alice"]
	m := doneMemo(t, a, uid, "uh buy a ladder")

	err := a.s.tidy(ctx, uid, m.ID, true)
	if _, ok := core.IsAPIKeyRequired(err); !ok {
		t.Fatalf("want api key required, got %v", err)
	}
	if c := f.calls(); len(c) != 1 || !c[0] {
		t.Fatalf("automatic tidy must be marked background: %v", c)
	}
	got := a.ok(a.alice, "GET", "/api/v1/memos/"+itoa(m.ID), nil)
	if got["ai_status"] != "needs_key" || got["tidy"] != "" || got["ai_setup_url"] != fakeSetup {
		t.Fatalf("memo after refusal: status %v tidy %q setup %v", got["ai_status"], got["tidy"], got["ai_setup_url"])
	}
	st := a.ok(a.alice, "GET", "/api/v1/ai/status", nil)
	if st["api_key"] != false || st["setup_url"] != fakeSetup || st["notice"] == nil {
		t.Fatalf("ai status: %v", st)
	}
	// Bob has no notice
	if st := a.ok(a.bob, "GET", "/api/v1/ai/status", nil); st["notice"] != nil {
		t.Fatalf("bob sees alice's notice: %v", st)
	}

	// the Tidy button: the person's own request, not marked
	out := a.ok(a.alice, "POST", "/api/v1/memos/"+itoa(m.ID)+"/tidy", nil)
	if c := f.calls(); len(c) != 2 || c[1] {
		t.Fatalf("Tidy button must not be background: %v", c)
	}
	if out["ai_status"] != "done" || out["tidy"] != "Buy a ladder." {
		t.Fatalf("after Tidy: %v %v", out["ai_status"], out["tidy"])
	}

	// a key in Pocket AI: automatic tidying works and the notice is cleared
	f.setKey(true)
	m2 := doneMemo(t, a, uid, "buy paint")
	if err := a.s.tidy(ctx, uid, m2.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, has := a.st.GetAIKeyNotice(ctx, uid); has {
		t.Fatal("notice kept after automatic tidy worked")
	}
	if st := a.ok(a.alice, "GET", "/api/v1/ai/status", nil); st["api_key"] != true || st["notice"] != nil {
		t.Fatalf("ai status with key: %v", st)
	}
}

// Old meetings re-tidied at start: after the first refusal the rest wait.
func TestRetidyOldStopsAtFirstRefusal(t *testing.T) {
	a, f := newPocketAIApp(t)
	ctx := context.Background()
	uid := a.ids["Alice"]
	for i := 0; i < 3; i++ {
		m := doneMemo(t, a, uid, "You: Hello.\nOthers: Hi.")
		m.Meeting = true
		m.Speakers = []store.Speaker{{Key: "You", State: store.SpeakerYou}, {Key: "S1", State: store.SpeakerUnknown}}
		m.Tidy = "Others: a\nOthers: b\nOthers: c"
		m.AIStatus = "done"
		if err := a.st.SaveMemo(ctx, uid, m); err != nil {
			t.Fatal(err)
		}
	}
	a.s.retidyOld(ctx)
	if c := f.calls(); len(c) != 1 || !c[0] {
		t.Fatalf("retidyOld asked %d times (%v), want once, in the background", len(c), c)
	}
	list, _ := a.st.MeetingsWithOldTidy(ctx)
	for _, x := range list {
		m, _ := a.st.GetMemo(ctx, uid, x.ID)
		if m.AIStatus != "done" || !strings.HasPrefix(m.Tidy, "Others:") {
			t.Fatalf("old tidy-up must stay as it was: %q %q", m.AIStatus, m.Tidy)
		}
	}
	if len(list) != 3 {
		t.Fatalf("meetings left to re-tidy: %d", len(list))
	}
}

// Speaker hints are only asked for by the app itself.
func TestSpeakerHintsAreBackground(t *testing.T) {
	a, f := newPocketAIApp(t)
	ctx := context.Background()
	uid := a.ids["Alice"]
	m := doneMemo(t, a, uid, "You: Hello Amra.\nOthers: Hi.")
	m.Meeting = true
	m.Speakers = []store.Speaker{{Key: "You", State: store.SpeakerYou}, {Key: "S1", State: store.SpeakerUnknown}}
	m.Segments = []store.Segment{{Start: 0, End: 2000, Text: "Hello Amra.", Speaker: "You"}, {Start: 2000, End: 3000, Text: "Hi.", Speaker: "S1"}}
	if err := a.st.SaveMemo(ctx, uid, m); err != nil {
		t.Fatal(err)
	}
	err := a.s.hints(ctx, uid, m.ID)
	if _, ok := core.IsAPIKeyRequired(err); !ok {
		t.Fatalf("hints: %v", err)
	}
	if c := f.calls(); len(c) != 1 || !c[0] {
		t.Fatalf("hints must be background: %v", c)
	}
	if _, has := a.st.GetAIKeyNotice(ctx, uid); !has {
		t.Fatal("no notice after refused hints")
	}
}
