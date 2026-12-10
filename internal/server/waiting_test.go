package server

import (
	"encoding/json"
	"fmt"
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

// waiting reads the list of what waits.
func (a *app) waiting(tok, query string) core.WaitingData {
	a.t.Helper()
	var d core.WaitingData
	if code := a.get(tok, "/api/v1/pocket/waiting"+query, &d); code != 200 {
		a.t.Fatalf("waiting%s: %d", query, code)
	}
	return d
}

// reqID is a request id for a decision, one per number.
func reqID(n int) string { return fmt.Sprintf("decide-request-%04d", n) }

// decide sends one decision; the sentence is the error's when it was refused.
func (a *app) decide(tok string, req int, memo int64, action, value string) (int, core.DecideResult, string) {
	a.t.Helper()
	body, _ := json.Marshal(core.DecideInput{RequestID: reqID(req), ID: itoa(memo), Kind: "memo", Action: action, Value: value})
	code, raw := a.raw(tok, "POST", "/api/v1/pocket/waiting", "application/json", body)
	var res core.DecideResult
	var e struct {
		Error string `json:"error"`
	}
	if code == 200 {
		if err := json.Unmarshal(raw, &res); err != nil {
			a.t.Fatalf("decide: %v (%s)", err, raw)
		}
	} else {
		_ = json.Unmarshal(raw, &e)
	}
	return code, res, e.Error
}

// stored reads a memo straight from the store.
func (a *app) stored(who string, id int64) *store.Memo {
	a.t.Helper()
	m, err := a.st.GetMemo(a.t.Context(), a.ids[who], id)
	if err != nil {
		a.t.Fatal(err)
	}
	return m
}

func actionsOf(d core.WaitingData, id int64) string {
	for _, it := range d.Items {
		if it.ID == itoa(id) {
			return strings.Join(it.Actions, ",")
		}
	}
	return "not on the list"
}

// The list is the person's inbox as the app counts and orders it: every memo
// not dealt with yet, newest first, with its words, length and when; nobody
// else's, nothing that left the inbox, and no more than asked for.
func TestPocketWaitingList(t *testing.T) {
	a := newApp(t, nil)
	now := time.Now().Add(-time.Hour)
	if d := a.waiting(a.alice, ""); d.Total != 0 || len(d.Items) != 0 || len(d.Kinds) != 2 {
		t.Fatalf("an empty inbox: %+v", d)
	}
	oldest := a.memo("Alice", store.Memo{Transcript: "Call the plumber about the boiler. He said mornings are best.", DurationMS: 21000}, now.Add(-72*time.Hour))
	meeting := a.memo("Alice", store.Memo{Title: "Team call", Meeting: true, Kind: "meeting", Transcript: "We said a lot.", Tidy: "Launch moves to March.", DurationMS: 45 * 60000, Starred: true}, now.Add(-24*time.Hour))
	busy := a.memo("Alice", store.Memo{Title: "Long interview", Status: store.StatusWorking, DurationMS: 30 * 60000}, now)
	a.memo("Alice", store.Memo{Title: "Dealt with", Transcript: "Done long ago.", Filed: true}, now)
	bobs := a.memo("Bob", store.Memo{Title: "Bob's shopping", Transcript: "Milk and eggs."}, now)

	d := a.waiting(a.alice, "")
	if d.Total != 3 || len(d.Items) != 3 || d.URL != "/inbox" {
		t.Fatalf("alice's list: %+v", d)
	}
	// the same number the app's own summary and inbox page show
	if s := a.ok(a.alice, "GET", "/api/v1/summary", nil); int(num(s, "inbox")) != d.Total {
		t.Errorf("summary says %v in the inbox, the list %d", s["inbox"], d.Total)
	}
	inbox := a.ok(a.alice, "GET", "/api/v1/memos?inbox=1", nil)
	if int(num(inbox, "total")) != d.Total {
		t.Errorf("the inbox page has %v, the list %d", inbox["total"], d.Total)
	}
	for i, m := range inbox["items"].([]any) {
		if got := itoa(int64(num(m.(map[string]any), "id"))); got != d.Items[i].ID {
			t.Errorf("place %d: the inbox has %s, the list %s", i, got, d.Items[i].ID)
		}
	}
	if d.Items[0].ID != itoa(busy) || d.Items[1].ID != itoa(meeting) || d.Items[2].ID != itoa(oldest) {
		t.Errorf("not newest first: %+v", d.Items)
	}

	first := d.Items[0]
	if first.Kind != "memo" || first.Title != "Long interview" || !strings.Contains(first.Detail, "30 min") || !strings.Contains(first.Detail, "being written out") || first.Text != "" {
		t.Errorf("a memo being written out: %+v", first)
	}
	m := d.Items[1]
	if m.Kind != "meeting" || m.Title != "Team call" || m.Text != "Launch moves to March." || !strings.Contains(m.Detail, "45 min") || m.URL != "/memos/"+itoa(meeting) {
		t.Errorf("meeting: %+v", m)
	}
	last := d.Items[2]
	if last.Kind != "memo" || last.Title != "Call the plumber about the boiler" || !strings.HasPrefix(last.Detail, "21 s · ") || !strings.HasPrefix(last.Text, "Call the plumber") {
		t.Errorf("a memo without a title: %+v", last)
	}
	if at, err := time.Parse(time.RFC3339, last.Since); err != nil || !strings.HasSuffix(last.Since, "Z") || !at.Equal(now.Add(-72*time.Hour).Truncate(time.Second)) {
		t.Errorf("since %q: %v", last.Since, err)
	}
	// no other app is connected: done and a star, and no star for a starred one
	if got := actionsOf(d, oldest); got != "done,star" {
		t.Errorf("actions without Notes and Tasks: %s", got)
	}
	if got := actionsOf(d, meeting); got != "done" {
		t.Errorf("actions of a starred meeting: %s", got)
	}
	for _, k := range d.Kinds {
		if len(k.Actions) != 4 || k.Actions[0].Action != "done" || k.Actions[0].Style != "primary" || k.One == "" || k.Many == "" {
			t.Errorf("kind %+v", k)
		}
		for _, act := range k.Actions {
			if act.Label == "" || act.What == "" || act.Style == "danger" || (act.Input != "") != (act.Action == "task") {
				t.Errorf("action %+v", act)
			}
		}
	}

	if d := a.waiting(a.alice, "?limit=2"); d.Total != 3 || len(d.Items) != 2 || d.Items[0].ID != itoa(busy) || d.Items[1].ID != itoa(meeting) {
		t.Errorf("limit 2: %+v", d)
	}
	if d := a.waiting(a.bob, ""); d.Total != 1 || len(d.Items) != 1 || d.Items[0].ID != itoa(bobs) {
		t.Errorf("bob's list: %+v", d)
	}
	if code, _ := a.raw("", "GET", "/api/v1/pocket/waiting", "", nil); code != http.StatusUnauthorized {
		t.Errorf("signed out: %d", code)
	}
}

// Done and Star do what the memo's own buttons do, to the person's own inbox
// memos only; the same request again answers the same and does nothing.
func TestPocketDecide(t *testing.T) {
	a := newApp(t, nil)
	now := time.Now().Add(-time.Hour)
	one := a.memo("Alice", store.Memo{Title: "Dentist on Friday", Transcript: "Book it before lunch."}, now)
	two := a.memo("Alice", store.Memo{Title: "Garden", Transcript: "Order the soil."}, now.Add(-time.Hour))
	bobs := a.memo("Bob", store.Memo{Title: "Bob's shopping", Transcript: "Milk and eggs."}, now)

	// a star: the memo stays on the list, without the star action
	code, res, _ := a.decide(a.alice, 1, two, "star", "")
	if code != 200 || res.Line != "Starred" || !res.Waiting || res.URL != "/memos/"+itoa(two) {
		t.Fatalf("star: %d %+v", code, res)
	}
	if m := a.stored("Alice", two); !m.Starred || m.Filed {
		t.Fatalf("after a star: starred %v, filed %v", m.Starred, m.Filed)
	}
	if d := a.waiting(a.alice, ""); d.Total != 2 || actionsOf(d, two) != "done" {
		t.Errorf("the list after a star: %+v", d)
	}

	// done: out of the inbox, kept
	code, res, _ = a.decide(a.alice, 2, one, "done", "")
	if code != 200 || res.Line != "Out of the inbox" || res.Waiting || res.URL != "/memos/"+itoa(one) {
		t.Fatalf("done: %d %+v", code, res)
	}
	if m := a.stored("Alice", one); !m.Filed || m.Title != "Dentist on Friday" || m.Transcript != "Book it before lunch." {
		t.Fatalf("after done: %+v", m)
	}
	if d := a.waiting(a.alice, ""); d.Total != 1 || d.Items[0].ID != itoa(two) {
		t.Errorf("the list after done: %+v", d)
	}
	if s := a.ok(a.alice, "GET", "/api/v1/summary", nil); num(s, "inbox") != 1 || num(s, "memos") != 2 {
		t.Errorf("summary after done: %v", s)
	}

	// the same request again: the same answer, and nothing is done a second
	// time, even when the memo is back in the inbox by then
	a.ok(a.alice, "PUT", "/api/v1/memos/"+itoa(one), map[string]any{"filed": false})
	if code, again, _ := a.decide(a.alice, 2, one, "done", ""); code != 200 || again != res {
		t.Errorf("done again: %d %+v", code, again)
	}
	if a.stored("Alice", one).Filed {
		t.Error("the same request filed the memo a second time")
	}
	// the same request id for something else is refused
	if code, _, msg := a.decide(a.alice, 2, two, "done", ""); code != http.StatusBadRequest || msg == "" {
		t.Errorf("a request id used twice: %d %q", code, msg)
	}
	if a.stored("Alice", two).Filed {
		t.Error("a reused request id filed another memo")
	}

	// no longer in the inbox: dealt with in the app itself, or deleted
	a.ok(a.alice, "PUT", "/api/v1/memos/"+itoa(one), map[string]any{"filed": true})
	for i, action := range []string{"done", "star"} {
		if code, _, msg := a.decide(a.alice, 10+i, one, action, ""); code != http.StatusNotFound || msg != core.ErrNotWaiting.Error() {
			t.Errorf("%s on a memo out of the inbox: %d %q", action, code, msg)
		}
	}
	if a.stored("Alice", one).Starred {
		t.Error("a memo out of the inbox was starred")
	}
	a.expect(http.StatusNoContent, a.alice, "DELETE", "/api/v1/memos/"+itoa(two), nil)
	if code, _, _ := a.decide(a.alice, 12, two, "done", ""); code != http.StatusNotFound {
		t.Errorf("a deleted memo: %d", code)
	}
	if code, _, _ := a.decide(a.alice, 13, 99999, "done", ""); code != http.StatusNotFound {
		t.Errorf("a memo that never was: %d", code)
	}

	// another person's memo does not wait for you, and stays as it is
	for i, action := range []string{"done", "star"} {
		if code, _, msg := a.decide(a.alice, 20+i, bobs, action, ""); code != http.StatusNotFound || msg != core.ErrNotWaiting.Error() {
			t.Errorf("%s on bob's memo as alice: %d %q", action, code, msg)
		}
	}
	if m := a.stored("Bob", bobs); m.Filed || m.Starred {
		t.Errorf("bob's memo was touched: filed %v, starred %v", m.Filed, m.Starred)
	}
	if code, _, _ := a.decide(a.bob, 22, bobs, "done", ""); code != 200 || !a.stored("Bob", bobs).Filed {
		t.Errorf("bob's own memo: %d", code)
	}

	// what the app does not offer here
	for i, action := range []string{"delete", "archive", ""} {
		if code, _, _ := a.decide(a.alice, 30+i, one, action, ""); code != http.StatusBadRequest {
			t.Errorf("action %q: %d", action, code)
		}
	}
	if code, _ := a.raw(a.alice, "POST", "/api/v1/pocket/waiting", "application/json", []byte(`{"request_id":"short","id":"1","kind":"memo","action":"done"}`)); code != http.StatusBadRequest {
		t.Errorf("a short request id: %d", code)
	}
}

// sibling is Pocket Notes or Pocket Tasks for the send tests: it keeps what
// it was sent and answers as told.
type sibling struct {
	*httptest.Server
	mu     sync.Mutex
	got    []map[string]any
	status int // answer with this instead of taking it (0 = take it)
}

func newSibling(t *testing.T, token, path string, id int) *sibling {
	t.Helper()
	sb := &sibling{}
	sb.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.Method != "POST" || r.URL.Path != path {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		sb.mu.Lock()
		sb.got = append(sb.got, body)
		status := sb.status
		sb.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "not today"})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": id, "title": body["title"]})
	}))
	t.Cleanup(sb.Close)
	return sb
}

func (sb *sibling) answer(status int) {
	sb.mu.Lock()
	sb.status = status
	sb.mu.Unlock()
}

func (sb *sibling) calls() int {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	return len(sb.got)
}

func (sb *sibling) last() map[string]any {
	sb.mu.Lock()
	defer sb.mu.Unlock()
	if len(sb.got) == 0 {
		return map[string]any{}
	}
	return sb.got[len(sb.got)-1]
}

// A note and a task go out the way the memo's own Send button sends them,
// once per request however often the request comes, and only for a person
// who reaches that app.
func TestPocketDecideSends(t *testing.T) {
	notes := newSibling(t, "nts", "/api/v1/notes", 5)
	tasks := newSibling(t, "tsk", "/api/v1/tasks", 77)
	a := newApp(t, nil)
	now := time.Now().Add(-time.Hour)
	one := a.memo("Alice", store.Memo{Title: "Boiler", Transcript: "um call the plumber about the boiler", Tidy: "Call the plumber about the boiler.", Summary: "The boiler needs a plumber."}, now)
	two := a.memo("Alice", store.Memo{Title: "Garden", Transcript: "Order the soil."}, now.Add(-time.Hour))
	wordless := a.memo("Alice", store.Memo{Title: "Long interview", Status: store.StatusWorking}, now.Add(-2*time.Hour))
	bobs := a.memo("Bob", store.Memo{Title: "Bob's shopping", Transcript: "Milk and eggs."}, now)

	// not connected: neither is offered, and asking all the same says why
	if d := a.waiting(a.alice, ""); actionsOf(d, one) != "done,star" {
		t.Fatalf("actions before connecting: %s", actionsOf(d, one))
	}
	code, _, msg := a.decide(a.alice, 1, one, "task", "Call the plumber")
	if code != http.StatusBadRequest || !strings.Contains(msg, "Pocket Tasks is not set up") {
		t.Fatalf("a task without Pocket Tasks: %d %q", code, msg)
	}
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{
		"tasks_mode": "direct", "tasks_url": tasks.URL, "tasks_token": "tsk", "tasks_public_url": "https://tasks.test",
		"notes_mode": "direct", "notes_url": notes.URL, "notes_token": "nts", "notes_public_url": "https://notes.test"})
	d := a.waiting(a.alice, "")
	if actionsOf(d, one) != "done,note,task,star" || actionsOf(d, wordless) != "done,task,star" {
		t.Fatalf("actions once connected: %s / %s", actionsOf(d, one), actionsOf(d, wordless))
	}
	// bob connected nothing: his list offers neither, and he cannot send
	if d := a.waiting(a.bob, ""); actionsOf(d, bobs) != "done,star" {
		t.Errorf("bob's actions: %s", actionsOf(d, bobs))
	}
	if code, _, _ := a.decide(a.bob, 2, bobs, "note", ""); code != http.StatusBadRequest || notes.calls() != 0 {
		t.Errorf("bob's note without Pocket Notes: %d, %d sent", code, notes.calls())
	}

	// a task: the same request as before now goes through (nothing was sent then)
	code, res, _ := a.decide(a.alice, 1, one, "task", "Call the plumber")
	if code != 200 || res.Line != "Added to Pocket Tasks" || res.Waiting || res.URL != "https://tasks.test/inbox?task=77" {
		t.Fatalf("task: %d %+v", code, res)
	}
	got := tasks.last()
	if tasks.calls() != 1 || got["title"] != "Call the plumber" || got["url"] != "http://voice.test/memos/"+itoa(one) || !strings.Contains(got["notes"].(string), "From a voice memo: Boiler") {
		t.Fatalf("the task sent: %d %v", tasks.calls(), got)
	}
	// as after the app's own send: remembered on the memo, out of the inbox
	m := a.stored("Alice", one)
	if !m.Filed || len(m.Sent) != 1 || m.Sent[0].App != "tasks" || m.Sent[0].Ref != "77" {
		t.Fatalf("the memo after a task: filed %v, sent %+v", m.Filed, m.Sent)
	}
	// the same request again: the same answer, no second task
	if code, again, _ := a.decide(a.alice, 1, one, "task", "Call the plumber"); code != 200 || again != res || tasks.calls() != 1 {
		t.Errorf("task again: %d %+v, %d sent", code, again, tasks.calls())
	}
	if len(a.stored("Alice", one).Sent) != 1 {
		t.Error("the same request was remembered twice")
	}
	// out of the inbox now: a new request finds nothing waiting
	if code, _, _ := a.decide(a.alice, 3, one, "note", ""); code != http.StatusNotFound || notes.calls() != 0 {
		t.Errorf("a note for a memo out of the inbox: %d, %d sent", code, notes.calls())
	}
	// a task needs its words
	if code, _, _ := a.decide(a.alice, 4, two, "task", ""); code != http.StatusBadRequest || tasks.calls() != 1 {
		t.Errorf("a task without words: %d, %d sent", code, tasks.calls())
	}
	// nobody sends another person's memo
	if code, _, msg := a.decide(a.alice, 5, bobs, "note", ""); code != http.StatusNotFound || msg != core.ErrNotWaiting.Error() || notes.calls() != 0 {
		t.Errorf("bob's memo as a note of alice's: %d %q, %d sent", code, msg, notes.calls())
	}
	if m := a.stored("Bob", bobs); m.Filed || len(m.Sent) != 0 {
		t.Errorf("bob's memo was touched: %+v", m)
	}

	// a note, with "sending takes a memo out of the inbox" switched off: it stays
	a.ok(a.alice, "PUT", "/api/v1/settings", map[string]any{"file_on_send": false})
	code, res, _ = a.decide(a.alice, 6, two, "note", "")
	if code != 200 || res.Line != "Saved in Pocket Notes" || !res.Waiting || res.URL != "https://notes.test/note/5" {
		t.Fatalf("note: %d %+v", code, res)
	}
	got = notes.last()
	if notes.calls() != 1 || got["title"] != "Garden" || got["category"] != "Voice" || !strings.HasPrefix(got["content"].(string), "Order the soil.") {
		t.Fatalf("the note sent: %d %v", notes.calls(), got)
	}
	if m := a.stored("Alice", two); m.Filed || len(m.Sent) != 1 || m.Sent[0].Kind != "note" {
		t.Fatalf("the memo after a note: filed %v, sent %+v", m.Filed, m.Sent)
	}
	// still on the list, without the note action; a second note is refused
	if d := a.waiting(a.alice, ""); actionsOf(d, two) != "done,task,star" {
		t.Errorf("actions after a note: %s", actionsOf(d, two))
	}
	if code, _, msg := a.decide(a.alice, 7, two, "note", ""); code != http.StatusBadRequest || !strings.Contains(msg, "already") || notes.calls() != 1 {
		t.Errorf("a second note: %d %q, %d sent", code, msg, notes.calls())
	}
	if code, again, _ := a.decide(a.alice, 6, two, "note", ""); code != 200 || again != res || notes.calls() != 1 {
		t.Errorf("note again: %d %+v, %d sent", code, again, notes.calls())
	}

	// a memo with no words yet cannot be a note
	if code, _, msg := a.decide(a.alice, 8, wordless, "note", ""); code != http.StatusBadRequest || !strings.Contains(msg, "there are no words to save yet") || notes.calls() != 1 {
		t.Errorf("a note without words: %d %q, %d sent", code, msg, notes.calls())
	}

	// Pocket Tasks says no: the person reads why, and the same request may be tried again
	tasks.answer(http.StatusUnprocessableEntity)
	if code, _, msg := a.decide(a.alice, 9, two, "task", "Order the soil"); code != http.StatusBadRequest || !strings.Contains(msg, "Pocket Tasks: HTTP 422: not today") || tasks.calls() != 2 {
		t.Errorf("a refused task: %d %q, %d sent", code, msg, tasks.calls())
	}
	// Pocket Tasks breaks without a clear answer: it may hold the task, so
	// the same request is not sent a second time
	tasks.answer(http.StatusInternalServerError)
	if code, _, msg := a.decide(a.alice, 9, two, "task", "Order the soil"); code != http.StatusInternalServerError || strings.Contains(msg, "HTTP") || tasks.calls() != 3 {
		t.Errorf("a task without an answer: %d %q, %d sent", code, msg, tasks.calls())
	}
	tasks.answer(0)
	if code, _, msg := a.decide(a.alice, 9, two, "task", "Order the soil"); code != http.StatusBadRequest || !strings.Contains(msg, "Look there before you send it again") || tasks.calls() != 3 {
		t.Errorf("the unanswered task again: %d %q, %d sent", code, msg, tasks.calls())
	}
	// a new press is a new request
	if code, res, _ := a.decide(a.alice, 10, two, "task", "Order the soil"); code != 200 || !res.Waiting || tasks.calls() != 4 {
		t.Errorf("a new request after that: %d %+v, %d sent", code, res, tasks.calls())
	}
	if m := a.stored("Alice", two); m.Filed || len(m.Sent) != 2 {
		t.Errorf("the memo in the end: filed %v, sent %+v", m.Filed, m.Sent)
	}
}

// Through a link token pocket:waiting reads the list and pocket:decide
// decides, each on that one route and method only, for the person the link
// acts for.
func TestPocketWaitingLinkScopes(t *testing.T) {
	c := newCapCore(t)
	a := newApp(t, func(cfg *config.Config) { cfg.CoreURL = c.URL })
	now := time.Now().Add(-time.Minute)
	one := a.memo("Alice", store.Memo{Title: "Dentist on Friday", Transcript: "Book it before lunch."}, now)
	two := a.memo("Alice", store.Memo{Title: "Garden", Transcript: "Order the soil."}, now.Add(-time.Hour))
	body := func(req int, memo int64) []byte {
		b, _ := json.Marshal(core.DecideInput{RequestID: reqID(req), ID: itoa(memo), Kind: "memo", Action: "done"})
		return b
	}

	// reading: pocket:waiting only
	for _, tok := range []string{"waiting", "decide", "search", "day", "widget", "capture", "read", "write", "transcribe"} {
		want := http.StatusForbidden
		if tok == "waiting" {
			want = http.StatusOK
		}
		if code, raw := a.raw("pcx_alice_"+tok, "GET", "/api/v1/pocket/waiting", "", nil); code != want {
			t.Errorf("GET the list with %s: %d, want %d (%s)", capScopes[tok], code, want, raw)
		}
	}
	// deciding: pocket:decide only
	for i, tok := range []string{"waiting", "search", "day", "widget", "capture", "read", "write", "transcribe"} {
		if code, raw := a.raw("pcx_alice_"+tok, "POST", "/api/v1/pocket/waiting", "application/json", body(i, one)); code != http.StatusForbidden {
			t.Errorf("POST a decision with %s: %d, want 403 (%s)", capScopes[tok], code, raw)
		}
	}
	if a.stored("Alice", one).Filed {
		t.Fatal("a link without pocket:decide filed a memo")
	}
	// neither opens anything else
	for _, tok := range []string{"waiting", "decide"} {
		for _, rt := range []struct{ method, path string }{
			{"GET", "/api/v1/memos"}, {"GET", "/api/v1/memos/" + itoa(one)}, {"GET", "/api/v1/memos/" + itoa(one) + "/audio"}, {"GET", "/api/v1/summary"},
			{"GET", "/api/v1/search?q=dentist"}, {"GET", "/api/v1/dictations"}, {"GET", "/api/v1/settings"}, {"GET", "/api/v1/export.json"},
			{"GET", "/api/v1/pocket/search?q=dentist"}, {"GET", "/api/v1/pocket/widget"}, {"GET", "/api/v1/pocket/day/" + time.Now().Format("2006-01-02")},
			{"GET", core.PortablePath}, {"POST", "/api/v1/memos"}, {"PUT", "/api/v1/memos/" + itoa(one)}, {"DELETE", "/api/v1/memos/" + itoa(one)},
			{"POST", "/api/v1/memos/" + itoa(one) + "/send"}, {"POST", "/api/v1/memos/" + itoa(one) + "/tidy"}, {"POST", "/api/v1/transcribe"},
		} {
			if code, _ := a.raw("pcx_alice_"+tok, rt.method, rt.path, "application/json", []byte(`{"filed":true}`)); code != http.StatusForbidden {
				t.Errorf("%s %s with %s: %d, want 403", rt.method, rt.path, capScopes[tok], code)
			}
		}
		// what is no route at all stays one
		for _, rt := range []struct{ method, path string }{
			{"PUT", "/api/v1/pocket/waiting"}, {"DELETE", "/api/v1/pocket/waiting"}, {"POST", "/api/v1/pocket/waiting/" + itoa(one)},
		} {
			if code, _ := a.raw("pcx_alice_"+tok, rt.method, rt.path, "application/json", body(30, one)); code != http.StatusForbidden && code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s with %s: %d", rt.method, rt.path, capScopes[tok], code)
			}
		}
		code, raw := a.raw("pcx_alice_"+tok, "GET", "/api/v1/auth/me", "", nil)
		if code != 200 || !strings.Contains(string(raw), "alice@example.com") {
			t.Errorf("auth/me with %s: %d %s", capScopes[tok], code, raw)
		}
	}
	if m := a.stored("Alice", one); m.Filed || m.Starred {
		t.Fatal("a memo changed on a route the link does not open")
	}

	// the link acts for one person: alice's list, and bob cannot decide her memo
	if d := a.waiting("pcx_alice_waiting", ""); d.Total != 2 || len(d.Items) != 2 || actionsOf(d, one) != "done,star" {
		t.Errorf("alice through the link: %+v", d)
	}
	if d := a.waiting("pcx_bob_waiting", ""); d.Total != 0 || len(d.Items) != 0 {
		t.Errorf("bob through the link: %+v", d)
	}
	if code, raw := a.raw("pcx_bob_decide", "POST", "/api/v1/pocket/waiting", "application/json", body(20, one)); code != http.StatusNotFound || a.stored("Alice", one).Filed {
		t.Errorf("bob's link on alice's memo: %d %s", code, raw)
	}
	// Pocket Hub decides about a memo it did not add itself
	code, raw := a.raw("pcx_alice_decide", "POST", "/api/v1/pocket/waiting", "application/json", body(21, one))
	if code != 200 || !strings.Contains(string(raw), "Out of the inbox") || !a.stored("Alice", one).Filed || a.stored("Alice", two).Filed {
		t.Errorf("alice's link: %d %s", code, raw)
	}
	if d := a.waiting("pcx_alice_waiting", ""); d.Total != 1 || d.Items[0].ID != itoa(two) {
		t.Errorf("alice's list after the decision: %+v", d)
	}
}
