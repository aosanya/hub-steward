package http

import (
	"context"
	"net/http"
	"strings"
	"time"

	"wakalaserver/internal/agencies"
	"wakalaserver/internal/memberpin"
	"wakalaserver/internal/session"
	"wakalaserver/internal/throttle"
)

const memberPinSignInPath = "/auth/member-signin"

const memberSessionTTL = 24 * time.Hour

const memberPinSignInRefusal = "that sign-in code and PIN do not match a sign-in"

const maxSignInCodeLength = 32

type memberPinSignInGuard struct {
	byClient  *throttle.Strikes
	byAddress *throttle.Strikes
	byCode    *throttle.Strikes
}

func newMemberPinSignInGuard() *memberPinSignInGuard {
	return &memberPinSignInGuard{
		byClient:  throttle.NewStrikes(throttle.PinSignInTrackedKeys, throttle.PinSignInTriesPerClient, throttle.PinSignInLockFor),
		byAddress: throttle.NewStrikes(throttle.PinSignInTrackedKeys, throttle.PinSignInTriesPerAddress, throttle.PinSignInLockFor),
		byCode:    throttle.NewStrikes(throttle.PinSignInTrackedKeys, throttle.PinSignInTriesPerCode, throttle.PinSignInCodeWindow),
	}
}

func (g *memberPinSignInGuard) forgive(code string) {
	g.byCode.Clear(code)
}

func memberPinSignInClientKey(code, client string) string {
	return code + "\x00" + client
}

func hasContactDetail(attributes map[string]any) bool {
	for _, name := range []string{"email", "phone"} {
		if held, ok := attributes[name]; ok && strings.TrimSpace(asText(held)) != "" {
			return true
		}
	}
	return false
}

func asText(v any) string {
	s, _ := v.(string)
	return s
}

func memberMayUseAPIN(ctx context.Context, reg agencies.Registry, rec memberpin.Record) bool {
	directory, err := reg.ActorManager(ctx, rec.InstanceID)
	if err != nil {
		return false
	}
	actor, err := directory.GetActor(ctx, rec.MemberID)
	if err != nil || actor.Deleted {
		return false
	}
	return !hasContactDetail(actor.Attributes)
}

func memberPinSignIn(reg agencies.Registry, store *memberpin.Store, sessions session.Manager, cookie CookieConfig, guard *memberPinSignInGuard) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			SignInCode string `json:"sign_in_code"`
			PIN        string `json:"pin"`
		}
		if err := readJSON(r, &in); err != nil {
			writeReadErr(w, err)
			return
		}
		code := memberpin.NormalizeCode(in.SignInCode)
		if code == "" || in.PIN == "" {
			writeErr(w, http.StatusBadRequest, "a sign-in code and a PIN are required")
			return
		}
		if len(code) > maxSignInCodeLength {
			writeErr(w, http.StatusBadRequest, "that sign-in code is too long to be one")
			return
		}
		now := time.Now()
		client := clientAddress(r)
		clientKey := memberPinSignInClientKey(code, client)

		if address, admitted := guard.byAddress.Take(client, now); !admitted {
			writeSignInLocked(w, address.LockedUntil, now)
			return
		}
		perClient, admitted := guard.byClient.Take(clientKey, now)
		if !admitted {
			writeSignInLocked(w, perClient.LockedUntil, now)
			return
		}

		rec, found, err := store.ByCode(r.Context(), code)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "internal error")
			return
		}
		perCode := throttle.Strike{}
		codeOpen := false
		if found {
			perCode, codeOpen = guard.byCode.Take(code, now)
		}

		matched := false
		if found && codeOpen && !rec.Locked && memberpin.ValidPIN(in.PIN) {
			matched = rec.Matches(in.PIN) && memberMayUseAPIN(r.Context(), reg, rec)
		} else {
			memberpin.AgainstNothing(in.PIN)
		}

		if !matched {
			if found && perCode.Failed >= throttle.PinSignInTriesPerCode && !rec.Locked {
				_ = store.Lock(r.Context(), code)
			}
			if perClient.Locked(now) {
				writeSignInLocked(w, perClient.LockedUntil, now)
				return
			}
			writeErr(w, http.StatusUnauthorized, memberPinSignInRefusal)
			return
		}

		guard.byClient.Clear(clientKey)
		guard.byAddress.Clear(client)
		guard.forgive(code)
		s, err := sessions.Mint(session.WithUserAgent(r.Context(), r.UserAgent()), rec.MemberID, memberSessionTTL)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "could not mint a session")
			return
		}
		http.SetCookie(w, sessionSetCookie(s, cookie))
		writeJSON(w, http.StatusCreated, map[string]any{"expires_at": s.ExpiresAt})
	}
}
