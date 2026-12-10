package server

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-voice/internal/store"
)

// Pocket Core app links (docs/links.md in pocket-homelab-core), Voice as
// the target: another Pocket app the person allowed in Core may act here for
// them with a pcx_ token, only within these scopes. Every route not listed
// in linkRoutes stays closed to it (403).

var linkOffers = []core.Offer{
	{Scope: "voice:read", Name: "See your voice memos", Description: "Read your voice memos: their words, the tidy version and summary, what they are about, where you sent them and the recording itself; your dictation history with its statistics, your dictionary and dictation styles — for your journal, dashboards and Pocket AI."},
	{Scope: "voice:write", Name: "Add voice memos", Description: "Add a recording or a dictated text as a memo to be written out and filed (\"keep this as a memo\"). It may change or remove only the memos that app added itself."},
	{Scope: "voice:transcribe", Name: "Write out speech on this server", Description: "Send a short recording and get its words back, written out by whisper on this server with your language and words settings, so dictation in other apps never leaves the box. It may also have dictated text tidied up (filler words out, punctuation, in the style for the app) or rewritten by a spoken instruction by your AI. The recording is not kept; the words of a dictation may be added to your dictation history, where you see each one with where it was made."},
}

// portable is what Pocket Move may copy out and bring in for a person
// (docs/move.md in pocket-homelab-core); Register adds move:export/import.
var portable = &core.Portable{
	Exports: []core.PortableExport{
		{Path: "/api/v1/export.json", File: "voice.json", Kind: core.KindPocket, Title: "Your memos with their words, tidy versions and summaries, folders, dictation history and dictionary (no recordings)"},
		{Path: "/api/v1/export.zip", File: "voice-recordings.zip", Kind: core.KindZip, Title: "Every recording with its words as a text file, a folder per day"},
	},
	Imports: []core.PortableImport{
		{Path: "/api/v1/import", Kind: core.KindPocket, ContentType: "application/json", Title: "Adds the memos (their words), folders, dictations and dictionary from another box; what you already have is left alone"},
	},
}

// capabilities are what Pocket Search, Pocket Day and Pocket Hub may ask
// every app (docs/capabilities.md in pocket-homelab-core); Register adds the
// pocket:search, pocket:day, pocket:widget, pocket:waiting and pocket:decide
// offers. Search, day, widget and the waiting list only read what is stored:
// nothing is written out, tidied, sent on or removed. A decision does one of
// waitingActions to one memo in the person's inbox (waiting.go). No quick
// capture: a memo is a recording.
var capabilities = core.Capabilities{
	Search: &core.Searchable{What: "Your memos and meetings by title, summary and words, and what you dictated",
		Kinds: []string{"memo", "meeting", "dictation"}, Bangs: []string{"voice", "memo", "memos"}},
	Day:    &core.DayFeed{Label: "Voice", One: "memo", Many: "memos", What: "The memos and meetings you recorded that day, and how much you dictated"},
	Widget: &core.Widget{Title: "Voice memos", What: "Your newest memos and meetings, the ones still being written out first"},
	Waiting: &core.WaitingList{What: "The memos and meetings in your inbox: the ones you have not dealt with yet", Kinds: []core.WaitingKind{
		{Kind: "memo", One: "voice memo", Many: "voice memos", Actions: waitingActions},
		{Kind: "meeting", One: "meeting", Many: "meetings", Actions: waitingActions},
	}},
}

type linkRoute struct {
	methods string
	path    *regexp.Regexp
	scope   string // "" = any linked app
}

var linkRoutes = []linkRoute{
	{"GET", regexp.MustCompile(`^/api/v1/auth/me$`), ""},
	{"GET", regexp.MustCompile(`^/api/v1/(memos|summary|search|tags|folders|folders/\d+|kinds|day/\d{4}-\d{2}-\d{2}|dictations|dictations/stats|dictionary|dictation/styles)$`), "voice:read"},
	{"GET", regexp.MustCompile(`^/api/v1/memos/\d+(/audio)?$`), "voice:read"},
	{"POST", regexp.MustCompile(`^/api/v1/memos$`), "voice:write"},
	{"PUT DELETE", regexp.MustCompile(`^/api/v1/memos/\d+$`), "voice:write"},
	{"GET", regexp.MustCompile(`^/api/v1/speech$`), "voice:transcribe"},
	{"POST", regexp.MustCompile(`^/api/v1/(transcribe|polish|rewrite)$`), "voice:transcribe"},
	// what was dictated, for the person's dictation history
	{"POST", regexp.MustCompile(`^/api/v1/dictations$`), "voice:transcribe"},
}

var errLinkScope = errors.New("outside the link's scope")

// linkAllows reports whether a link token with these scopes may make this request.
func linkAllows(scopes []string, r *http.Request) bool {
	if portable.LinkAllows(scopes, r) || capabilities.LinkAllows(scopes, r) {
		return true
	}
	for _, lr := range linkRoutes {
		if !strings.Contains(" "+lr.methods+" ", " "+r.Method+" ") || !lr.path.MatchString(r.URL.Path) {
			continue
		}
		if lr.scope == "" {
			return true
		}
		for _, sc := range scopes {
			if sc == lr.scope {
				return true
			}
		}
	}
	return false
}

// linkUser validates a pcx_ token, checks the route against its scopes and
// maps it to the person it acts for. The second value is the acting app's slug.
func (s *Server) linkUser(ctx context.Context, tok string, r *http.Request) (*store.User, string, error) {
	in, err := s.core.Introspect(ctx, tok)
	if err != nil {
		return nil, "", err
	}
	if !in.Active || !in.Delegated() || in.Audience != "voice" || in.User == nil || in.User.Email == "" || in.App == nil || in.App.Slug == "" {
		return nil, "", http.ErrNoCookie
	}
	if !linkAllows(strings.Fields(in.Scope), r) {
		return nil, "", errLinkScope
	}
	u, err := s.coreIdentityUser(ctx, in)
	return u, in.App.Slug, err
}

const linkAppKey ctxKey = 2

// linkApp is the acting app's slug when the request came in on a link token.
func linkApp(ctx context.Context) string {
	a, _ := ctx.Value(linkAppKey).(string)
	return a
}
