package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/zalo"
)

const (
	exZaloToken = "zalo-at-SECRET-1234567890"
	exZaloUser  = "5550001112223334445"
)

// fakeZalo maps access tokens to Zalo ids; any other token is rejected by "Graph".
type fakeZalo struct {
	users map[string]string
	err   error
	calls int
}

func (f *fakeZalo) Me(_ context.Context, accessToken string) (string, error) {
	f.calls++
	if f.err != nil {
		return "", f.err
	}
	id, ok := f.users[accessToken]
	if !ok {
		return "", zalo.ErrZaloTokenInvalid
	}
	return id, nil
}

type fakeMembers struct {
	rows map[string][]members.Membership
	err  error
}

func (f *fakeMembers) ActiveMemberships(_ context.Context, userID string) ([]members.Membership, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.rows[userID], nil
}

type exchangeFixture struct {
	h       *ZaloExchangeHandler
	zalo    *fakeZalo
	members *fakeMembers
	keys    KeySet
	logs    *bytes.Buffer
	mux     *http.ServeMux
}

func newExchangeFixture(t *testing.T) *exchangeFixture {
	t.Helper()
	spec, pub := newSigningSpec(t, "s1")
	keys := KeySet{"s1": pub}
	iss, err := ParseSigningKey(spec, keys)
	if err != nil {
		t.Fatalf("signing key: %v", err)
	}
	f := &exchangeFixture{
		zalo:    &fakeZalo{users: map[string]string{exZaloToken: exZaloUser}},
		members: &fakeMembers{rows: map[string][]members.Membership{}},
		keys:    keys,
		logs:    &bytes.Buffer{},
		mux:     http.NewServeMux(),
	}
	f.h = NewZaloExchangeHandler(f.zalo, f.members, iss, slog.New(slog.NewJSONHandler(f.logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	f.h.Register(f.mux)
	return f
}

func (f *exchangeFixture) post(t *testing.T, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/auth/zalo/exchange", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	out := map[string]any{}
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
	}
	return rec, out
}

func exchangeBody(token string, hostID int64) string {
	if hostID == 0 {
		return `{"accessToken":"` + token + `"}`
	}
	b, err := json.Marshal(map[string]any{"accessToken": token, "hostId": hostID})
	if err != nil {
		panic(err)
	}
	return string(b)
}

// assertNoSecretsLogged: neither the Zalo token, the Zalo user id nor any JWT reaches logs.
func (f *exchangeFixture) assertNoSecretsLogged(t *testing.T, extra ...string) {
	t.Helper()
	logs := f.logs.String()
	for _, s := range append([]string{exZaloToken, exZaloUser, "eyJ"}, extra...) {
		if s != "" && strings.Contains(logs, s) {
			t.Fatalf("logs contain %q: %s", s, logs)
		}
	}
}

func timeField(t *testing.T, m map[string]any, key string) time.Time {
	t.Helper()
	s, _ := m[key].(string)
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("%s = %v: %v", key, m[key], err)
	}
	return v
}
