package http

import (
	"context"
	"errors"
	"net/http"

	ai "github.com/aosanya/mwanachama-backend-ai"
	aimodels "github.com/aosanya/mwanachama-backend-ai/models"

	"wakalaserver/internal/accounts"
)

const (
	markSuggestPattern = "POST /instances/{instanceID}/marking/suggest"
	suggestMaxTokens   = 1024
)

type suggestRequest struct {
	AccountID string         `json:"account_id"`
	RoleID    string         `json:"role_id"`
	Picture   suggestPicture `json:"picture"`
	Sums      []suggestSum   `json:"sums"`
}

type suggestUsage struct {
	TokensIn  int `json:"tokens_in"`
	TokensOut int `json:"tokens_out"`
}

type suggestAnswer struct {
	Marks []suggestMark `json:"marks"`
	Usage suggestUsage  `json:"usage"`
}

func (d *Deps) registerMarkSuggestRoute(mux *http.ServeMux, auth callers) {
	mux.HandleFunc(markSuggestPattern, auth.require(d.suggestMarks))
}

func (d *Deps) suggestMarks(w http.ResponseWriter, r *http.Request) {
	instanceID := r.PathValue("instanceID")
	if _, err := admittedRole(r.Context(), d.Registry, instanceID); err != nil {
		writeInstanceErr(w, err)
		return
	}
	manager, err := d.suggestManager(r.Context(), instanceID)
	if err != nil {
		writeInstanceErr(w, err)
		return
	}
	if manager == nil {
		writeErr(w, http.StatusServiceUnavailable, "the AI help is not set up")
		return
	}
	var in suggestRequest
	if err := readJSON(r, &in); err != nil {
		writeReadErr(w, err)
		return
	}
	if err := validSuggestSums(in.Sums); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	caller := accounts.IDFromContext(r.Context())
	picture, err := d.pictureShelf().suggestPictureOf(r.Context(), instanceID, caller, in.Picture)
	if err != nil {
		writeSuggestPictureErr(w, err)
		return
	}
	reply, err := askForMarks(r.Context(), manager, instanceID, caller, in, picture)
	if err != nil {
		writeSuggestChatErr(w, err)
		return
	}
	marks, err := parseSuggestion(reply.Message.Content, in.Sums)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, errUnreadable.Error())
		return
	}
	writeJSON(w, http.StatusOK, suggestAnswer{Marks: marks, Usage: suggestUsage{TokensIn: reply.InputTokens, TokensOut: reply.OutputTokens}})
}

func (d *Deps) suggestManager(ctx context.Context, instanceID string) (ai.Manager, error) {
	if d.AI == nil {
		return nil, nil
	}
	return d.AI(ctx, instanceID)
}

func askForMarks(ctx context.Context, manager ai.Manager, instanceID, caller string, in suggestRequest, picture heldPicture) (ai.ChatReply, error) {
	accountID := in.AccountID
	if accountID == "" {
		account, err := manager.GetDefaultAccount(ctx, instanceID)
		if err != nil {
			return ai.ChatReply{}, err
		}
		accountID = account.ID
	}
	return manager.ChatAccountAs(ctx, instanceID, accountID, caller, ai.ChatInput{
		Messages: []ai.ChatMessage{{
			Role:    "user",
			Content: suggestPrompt(in.Sums),
			Parts:   []ai.ChatPart{{Type: "image", MediaType: picture.media, Data: picture.data}},
		}},
		MaxTokens: suggestMaxTokens,
		RoleID:    in.RoleID,
		Kind:      aimodels.KindChat,
		Timeout:   aiChatTimeout,
	})
}

func writeSuggestPictureErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errPictureMissing):
		writeErr(w, http.StatusNotFound, err.Error())
	case errors.Is(err, errPictureChoice), errors.Is(err, errPictureSize), errors.Is(err, errPictureType), errors.Is(err, errPictureEncoding):
		writeErr(w, http.StatusBadRequest, err.Error())
	default:
		writeInstanceErr(w, err)
	}
}

func writeSuggestChatErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ai.ErrAssistantLimit), errors.Is(err, ai.ErrLimitReached):
		writeErr(w, http.StatusTooManyRequests, "limit reached: "+err.Error())
	case errors.Is(err, ai.ErrInvalidChat):
		writeErr(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ai.ErrAccountNotFound), errors.Is(err, ai.ErrRoleNotFound):
		writeErr(w, http.StatusNotFound, err.Error())
	case isUnsetChat(err):
		writeErr(w, http.StatusConflict, err.Error())
	case isModelFailure(err):
		writeErr(w, http.StatusBadGateway, "the AI company could not answer")
	default:
		writeInternalErr(w, err)
	}
}

func isUnsetChat(err error) bool {
	for _, known := range []error{ai.ErrNoDefaultAccount, ai.ErrAccountOff, ai.ErrNoKey, ai.ErrChatUnsupported, ai.ErrChatModelUnavailable} {
		if errors.Is(err, known) {
			return true
		}
	}
	return false
}

func isModelFailure(err error) bool {
	for _, known := range []error{ai.ErrModelRefused, ai.ErrModelUnreached, ai.ErrModelError, ai.ErrModelRedirected, ai.ErrModelRateLimited, ai.ErrModelForbidden} {
		if errors.Is(err, known) {
			return true
		}
	}
	return false
}
