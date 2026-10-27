package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/zalo"
)

const (
	joinCode      = "VI-ABCDE-12345"
	joinCanonical = "VIABCDE12345"
	joinName      = "Trần Thị Lan"
)

type fakeInvites struct {
	err   error
	calls []string // "user|code|name"
}

func (f *fakeInvites) RedeemInvite(_ context.Context, userID, code, displayName string) (members.Membership, error) {
	f.calls = append(f.calls, userID+"|"+code+"|"+displayName)
	if f.err != nil {
		return members.Membership{}, f.err
	}
	return members.Membership{HostID: 7, HostName: "Villa A", Role: tenant.RoleCTV}, nil
}

type joinFixture struct {
	mux     *http.ServeMux
	zalo    *fakeZalo
	invites *fakeInvites
	keys    KeySet
	logs    *bytes.Buffer
}

func newJoinFixture(t *testing.T) *joinFixture {
	t.Helper()
	spec, pub := newSigningSpec(t, "s1")
	keys := KeySet{"s1": pub}
	iss, err := ParseSigningKey(spec, keys)
	if err != nil {
		t.Fatalf("signing key: %v", err)
	}
	f := &joinFixture{
		mux: http.NewServeMux(), zalo: &fakeZalo{users: map[string]string{exZaloToken: exZaloUser}},
		invites: &fakeInvites{}, keys: keys, logs: &bytes.Buffer{},
	}
	NewZaloJoinHandler(f.zalo, f.invites, iss, slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))).Register(f.mux)
	return f
}

func joinBody(token, code, name string) string {
	b, err := json.Marshal(map[string]string{"accessToken": token, "code": code, "displayName": name})
	if err != nil {
		panic(err)
	}
	return string(b)
}

func (f *joinFixture) post(t *testing.T, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/auth/zalo/join", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	out := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	return rec.Code, out
}

func (f *joinFixture) assertClean(t *testing.T) {
	t.Helper()
	for _, s := range []string{exZaloToken, exZaloUser, "eyJ", joinCanonical, "ABCDE", "Lan"} {
		if strings.Contains(f.logs.String(), s) {
			t.Fatalf("logs contain %q: %s", s, f.logs.String())
		}
	}
}

func TestJoin_RedeemsNormalizedCodeAndIssuesSession(t *testing.T) {
	f := newJoinFixture(t)
	code, out := f.post(t, joinBody(exZaloToken, " vi-abcde-12345 ", "  "+joinName+" "))
	if code != http.StatusOK || out["kind"] != "session" || out["hostId"] != float64(7) || out["role"] != "ctv" {
		t.Fatalf("join = %d %v", code, out)
	}
	if len(f.invites.calls) != 1 || f.invites.calls[0] != exZaloUser+"|"+joinCanonical+"|"+joinName {
		t.Fatalf("redeem calls = %v", f.invites.calls)
	}
	tok, _ := out["token"].(string)
	if p, err := NewVerifier(f.keys).Verify(tok); err != nil || p != (Principal{Subject: exZaloUser, HostID: 7, Role: tenant.RoleCTV}) {
		t.Fatalf("token = %+v, %v", p, err)
	}
	f.assertClean(t)
}

func TestJoin_Rejections(t *testing.T) {
	cases := []struct {
		name      string
		redeemErr error
		zaloErr   error
		body      string
		status    int
		code      string
		graphUsed bool
	}{
		{"invite invalid/expired/used", members.ErrInviteInvalid, nil, joinBody(exZaloToken, joinCode, joinName), http.StatusBadRequest, "invite_invalid", true},
		{"already member", members.ErrAlreadyMember, nil, joinBody(exZaloToken, joinCode, joinName), http.StatusConflict, "already_member", true},
		{"store down", errors.New("db down"), nil, joinBody(exZaloToken, joinCode, joinName), http.StatusInternalServerError, "internal", true},
		{"zalo rejects", nil, zalo.ErrZaloTokenInvalid, joinBody(exZaloToken, joinCode, joinName), http.StatusUnauthorized, "zalo_token_invalid", true},
		{"zalo down", nil, zalo.ErrZaloUnavailable, joinBody(exZaloToken, joinCode, joinName), http.StatusServiceUnavailable, "zalo_unavailable", true},
		{"malformed code", nil, nil, joinBody(exZaloToken, "VI-ABCDU-12345", joinName), http.StatusBadRequest, "invite_invalid", false},
		{"empty name", nil, nil, joinBody(exZaloToken, joinCode, "   "), http.StatusBadRequest, "invalid_body", false},
		{"name too long", nil, nil, joinBody(exZaloToken, joinCode, strings.Repeat("Ơ", 81)), http.StatusBadRequest, "invalid_body", false},
		{"name control char", nil, nil, joinBody(exZaloToken, joinCode, "Lan\u0007"), http.StatusBadRequest, "invalid_body", false},
		{"bad token", nil, nil, joinBody("a b", joinCode, joinName), http.StatusBadRequest, "invalid_body", false},
		{"unknown field", nil, nil, `{"accessToken":"t","code":"` + joinCode + `","displayName":"x","hostId":1}`, http.StatusBadRequest, "invalid_body", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newJoinFixture(t)
			f.invites.err, f.zalo.err = c.redeemErr, c.zaloErr
			code, out := f.post(t, c.body)
			if code != c.status || out["error"] != c.code || out["token"] != nil {
				t.Fatalf("got %d %v; want %d %s", code, out, c.status, c.code)
			}
			if (f.zalo.calls > 0) != c.graphUsed {
				t.Fatalf("graph calls = %d", f.zalo.calls)
			}
			f.assertClean(t)
		})
	}
}

// 80 Vietnamese characters (multi-byte) are within the limit: the cap counts runes.
func TestJoin_NameLimitCountsRunes(t *testing.T) {
	f := newJoinFixture(t)
	if code, out := f.post(t, joinBody(exZaloToken, joinCode, strings.Repeat("Ơ", 80))); code != http.StatusOK {
		t.Fatalf("80 runes = %d %v", code, out)
	}
}
