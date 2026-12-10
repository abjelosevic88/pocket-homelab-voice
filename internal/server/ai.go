package server

import (
	"context"
	"net/http"
	"time"

	core "github.com/abjelosevic88/pocket-homelab-core/sdk"
	"github.com/abjelosevic88/pocket-homelab-voice/internal/ai"
	"github.com/abjelosevic88/pocket-homelab-voice/internal/store"
)

// aiFor is the person's AI: Pocket AI through Core, their own
// OpenAI-compatible key, or nil with why.
func (s *Server) aiFor(ctx context.Context, uid int64, st store.Settings) (*ai.Client, string, string) {
	email := ""
	if u, err := s.store.GetUser(ctx, uid); err == nil {
		email = u.Email
	}
	pocket, status := s.core.SelectAI(ctx, email, st.AIProvider, st.OpenAIKey != "")
	if pocket != nil {
		if !status.Ready {
			return nil, "", "Pocket AI: " + status.Detail
		}
		c := ai.New("", "", "", 150*time.Second)
		c.Pocket = pocket.WithModel(st.AIPocketModel)
		return c, "pocket", ""
	}
	if st.OpenAIKey == "" {
		return nil, "", status.Detail
	}
	return ai.New(st.OpenAIBaseURL, st.OpenAIKey, st.OpenAIModel, 150*time.Second), "openai", ""
}

// keyNeeded: Pocket AI refused automatic work because the person has no
// Anthropic API key there. It records the person's notice (shown in Settings
// and on the memo) and reports true; any other error reports false.
func (s *Server) keyNeeded(ctx context.Context, uid int64, err error) (*core.APIKeyRequiredError, bool) {
	e, ok := core.IsAPIKeyRequired(err)
	if !ok {
		return nil, false
	}
	_ = s.store.SetAIKeyNotice(ctx, uid, &store.AIKeyNotice{Message: e.Message, SetupURL: e.SetupURL, At: time.Now().UTC().Format(time.RFC3339)})
	s.log.Info("automatic AI work needs an API key in Pocket AI", "user", uid)
	return e, true
}

// keyWorked: automatic work went through, so any old notice is out of date.
func (s *Server) keyWorked(ctx context.Context, uid int64, used string) {
	if used == "pocket" {
		if _, had := s.store.GetAIKeyNotice(ctx, uid); had {
			_ = s.store.SetAIKeyNotice(ctx, uid, nil)
		}
	}
}

// handleAIStatus says whether the person's AI is ready and, with Pocket AI,
// whether it has the API key automatic work needs (api_key, setup_url).
func (s *Server) handleAIStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	uid := actorID(ctx)
	st, _ := s.store.GetSettings(ctx, uid)
	cl, used, why := s.aiFor(ctx, uid, st)
	out := map[string]any{"ready": cl != nil, "provider": used, "detail": why}
	notice, hasNotice := s.store.GetAIKeyNotice(ctx, uid)
	if cl != nil && used == "pocket" {
		mctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		models, err := cl.Pocket.Models(mctx)
		cancel()
		if err == nil {
			out["api_key"] = models.APIKey
			out["setup_url"] = models.SetupURL
			if models.APIKey && hasNotice {
				_ = s.store.SetAIKeyNotice(ctx, uid, nil)
				hasNotice = false
			}
		}
	}
	if hasNotice {
		out["notice"] = notice
		if out["setup_url"] == nil || out["setup_url"] == "" {
			out["setup_url"] = notice.SetupURL
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleAIModels(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, status := s.core.SelectAI(ctx, userFrom(ctx).Email, "pocket", false)
	if c == nil || !status.Ready {
		writeErr(w, http.StatusServiceUnavailable, status.Detail)
		return
	}
	models, err := c.Models(ctx)
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models)
}

func validAIProvider(v string) bool { return core.ValidAIProvider(v) }

func validPocketModel(v string) bool { return core.ValidInferenceModel(v) }
