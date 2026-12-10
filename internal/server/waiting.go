package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-voice/internal/store"
)

// What waits for the person here, for one list across the apps (Pocket Hub's
// "Needs you"; capabilities in links.go, docs/capabilities.md in
// pocket-homelab-core): the memos in their inbox, and what can be done about
// one from there. A decision is one of the app's own buttons on one of the
// person's own inbox memos, run by what that button runs: nothing else can be
// changed through it, and nothing is removed.

// The decisions, by the words sent back. note and task are also the targets
// of a send (sendTargets).
const (
	decideDone = "done"
	decideNote = "note"
	decideTask = "task"
	decideStar = "star"
)

// waitingActions are what can be done about a memo in the inbox, the usual
// one first. There is no delete: a deleted memo is gone for good here.
var waitingActions = []core.WaitingAction{
	{Action: decideDone, Label: "Done", What: "Keeps the memo and takes it out of the inbox", Style: "primary"},
	{Action: decideNote, Label: "Save as a note", What: "Saves the words as a note in Pocket Notes, in the folder you chose for memos"},
	{Action: decideTask, Label: "Make a task", What: "Adds a task to Pocket Tasks under the words you give, with a link back to the memo", Input: "text"},
	{Action: decideStar, Label: "Star", What: "Stars the memo; it stays in the inbox"},
}

// decideLines say what a decision did, as the app's own pages say it.
var decideLines = map[string]string{
	decideDone: "Out of the inbox", decideNote: "Saved in Pocket Notes", decideTask: "Added to Pocket Tasks", decideStar: "Starred",
}

// inboxPath opens the inbox.
const inboxPath = "/inbox"

// waitingTitle is the memo's title, else its first words, else what the
// app's pages show without either.
func waitingTitle(m *store.Memo) string {
	return firstNonEmpty(strings.TrimSpace(m.Title), firstWords(m.Transcript, 7), memoTitle(m))
}

// isNote: the memo was saved as a note before.
func isNote(m *store.Memo) bool {
	for _, x := range m.Sent {
		if x.Kind == "note" {
			return true
		}
	}
	return false
}

// sendable reports whether the person can send to Pocket Notes and Pocket
// Tasks now, as the Send buttons see it (Settings → Connected apps; nothing
// is issued). An app that does not answer in time counts as not there.
func (s *Server) sendable(ctx context.Context, uid int64) (notes, tasks bool) {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	cl := s.clients(ctx, uid)
	_, n, _ := s.connStatus(ctx, cl.u, cl.st, appNotes)
	_, t, _ := s.connStatus(ctx, cl.u, cl.st, appTasks)
	return n != "", t != ""
}

// waitingFit narrows the actions to the ones that fit a memo: a note only
// when there are words and it is not a note yet, a task and a note only when
// the person reaches that app, a star only without one.
func waitingFit(m *store.Memo, notes, tasks bool) []string {
	fit := []string{decideDone}
	if notes && memoText(m) != "" && !isNote(m) {
		fit = append(fit, decideNote)
	}
	if tasks {
		fit = append(fit, decideTask)
	}
	if !m.Starred {
		fit = append(fit, decideStar)
	}
	return fit
}

// pocketWaiting is the person's inbox as the app's own Inbox page lists it
// (GET /memos?inbox=1) and its summary counts it: every memo and meeting not
// marked done or sent on yet, newest first. That includes the few still
// being written out, which the inbox shows too; the detail says so.
func (s *Server) pocketWaiting(r *http.Request, limit int) (*core.WaitingData, error) {
	ctx, uid := r.Context(), actorID(r.Context())
	ms, total, err := s.store.ListMemos(ctx, uid, store.MemoFilter{Inbox: true, Limit: limit})
	if err != nil {
		return nil, err
	}
	if total == 0 {
		return nil, nil
	}
	notes, tasks := s.sendable(ctx, uid)
	now := time.Now()
	out := &core.WaitingData{Total: total, URL: inboxPath, Items: make([]core.WaitingItem, 0, len(ms))}
	for i := range ms {
		m := &ms[i]
		it := core.WaitingItem{ID: itoa(m.ID), Kind: memoKind(m), Title: waitingTitle(m), Detail: widgetDetail(m, now),
			Text: memoText(m), URL: memoPath(m.ID), Actions: waitingFit(m, notes, tasks)}
		if at := recordedAt(m); !at.IsZero() {
			it.Since = at.UTC().Format(time.RFC3339)
		}
		out.Items = append(out.Items, it)
	}
	return out, nil
}

// decideLock is one person's decisions one at a time, so the same request
// sent twice at once is done once and answered twice.
func (s *Server) decideLock(uid int64) *sync.Mutex {
	mu, _ := s.decideMus.LoadOrStore(uid, &sync.Mutex{})
	return mu.(*sync.Mutex)
}

// pocketDecide does one of waitingActions to one memo in the person's inbox.
// A memo that is not theirs, is gone or is out of the inbox already answers
// core.ErrNotWaiting and nothing is touched. A linked app decides for the
// person about any of their inbox memos (that is what pocket:decide allows),
// not only the ones it added itself as with voice:write.
//
// The same request_id again answers what it answered and does nothing: the
// answer is kept as a receipt (pocket_operations) and read before anything
// else. A send to another app is also marked as tried before it goes out; the
// mark stays when that app may have taken it without saying so, and the same
// request is then refused instead of sent a second time.
func (s *Server) pocketDecide(r *http.Request, in core.DecideInput) (*core.DecideResult, error) {
	// finished even when the asker hangs up, so the request sent again finds its answer
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 45*time.Second)
	defer cancel()
	uid := actorID(ctx)
	op, err := core.NewOperation(fmt.Sprintf("voice:user:%d:%s", uid, core.WaitingPath), in.RequestID, in)
	if err != nil {
		return nil, err
	}
	mu := s.decideLock(uid)
	mu.Lock()
	defer mu.Unlock()

	var res core.DecideResult
	switch found, err := op.Replay(ctx, s.store.DB, &res); {
	case errors.Is(err, core.ErrOperationConflict):
		return nil, fmt.Errorf("%w: this request was already used for another decision", core.ErrDecide)
	case err != nil:
		return nil, err
	case found:
		return &res, nil
	}

	id, err := strconv.ParseInt(in.ID, 10, 64)
	if err != nil || id <= 0 {
		return nil, core.ErrNotWaiting
	}
	m, err := s.store.GetMemo(ctx, uid, id)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, core.ErrNotWaiting
	case err != nil:
		return nil, err
	case m.Filed:
		return nil, core.ErrNotWaiting
	}

	claim := ""
	switch in.Action {
	case decideDone, decideStar:
		// what PUT /memos/{id} does with {filed: true} or {starred: true}
		if in.Action == decideDone {
			m.Filed = true
		} else {
			m.Starred = true
		}
		if err := s.store.SaveMemo(ctx, uid, m); err != nil {
			return nil, err
		}
		res = core.DecideResult{Line: decideLines[in.Action], Waiting: !m.Filed, URL: memoPath(m.ID)}
	case decideNote, decideTask:
		// what POST /memos/{id}/send does with {to: "note"} or {to: "task", title}
		send := sendInput{To: in.Action}
		if in.Action == decideTask {
			send.Title = in.Value
		} else if isNote(m) {
			return nil, fmt.Errorf("%w: this memo is a note in Pocket Notes already", core.ErrDecide)
		}
		claim = fmt.Sprintf("decide:%d:%s", uid, in.RequestID)
		if _, _, tried := s.store.CacheGet(ctx, claim); tried {
			return nil, fmt.Errorf("%w: this was sent to %s before and no answer came back. Look there before you send it again", core.ErrDecide, sendTargets[in.Action].app.name)
		}
		if err := s.store.CachePut(ctx, claim, "sent"); err != nil {
			return nil, err
		}
		sent, after, f := s.sendMemo(ctx, uid, m, send)
		if f != nil {
			if f.unsure {
				return nil, f.err // the mark stays
			}
			_ = s.store.CacheDrop(ctx, claim)
			// a sentence the person can act on: the app is not connected, or it said no
			if f.err == nil || f.status == http.StatusBadGateway || isNotConnected(f.err) {
				return nil, fmt.Errorf("%w: %s", core.ErrDecide, f.msg)
			}
			return nil, f.err
		}
		res = core.DecideResult{Line: decideLines[in.Action], Waiting: !after.Filed, URL: firstNonEmpty(sent.URL, memoPath(m.ID))}
	default:
		return nil, fmt.Errorf("%w: this cannot be done to a memo here", core.ErrDecide)
	}

	if err := s.keepDecision(ctx, op, res); err != nil {
		// It is done all the same. Without the receipt the same request again
		// finds a memo that is out of the inbox, a star that is there, or the
		// mark of a send: none of them acts twice.
		s.log.Warn("decide: the receipt was not kept", "err", err)
	} else if claim != "" {
		_ = s.store.CacheDrop(ctx, claim)
	}
	return &res, nil
}

// keepDecision writes the answer of a decision down for the same request.
func (s *Server) keepDecision(ctx context.Context, op *core.Operation, res core.DecideResult) error {
	tx, err := s.store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := op.Save(ctx, tx, res); err != nil {
		return err
	}
	return tx.Commit()
}
