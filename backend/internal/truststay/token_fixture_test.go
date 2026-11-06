package truststay

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
)

type keyPair struct {
	seedB64 string
	pub     ed25519.PublicKey
}

func newKeyPair(t *testing.T) keyPair {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	return keyPair{seedB64: base64.StdEncoding.EncodeToString(priv.Seed()), pub: pub}
}

func (k keyPair) pubSpec(kid string) string {
	return kid + ":" + auth.EncodePublicKey(k.pub)
}

// newSignerVerifier: active key ts1 (+ a rotated-out ts0 still accepted for verification).
func newSignerVerifier(t *testing.T) (*Signer, *Verifier) {
	t.Helper()
	cur, old := newKeyPair(t), newKeyPair(t)
	s, v, err := ParseKeys("ts1:"+cur.seedB64, cur.pubSpec("ts1")+","+old.pubSpec("ts0"), auth.KeySet{})
	if err != nil {
		t.Fatalf("keys: %v", err)
	}
	return s, v
}
