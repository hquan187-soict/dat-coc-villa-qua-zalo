package truststay

import (
	"strings"
	"testing"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
)

func TestParseKeys_Rejects(t *testing.T) {
	cur, other := newKeyPair(t), newKeyPair(t)
	jwt := newKeyPair(t)
	cases := map[string][3]string{
		"signing kid not published": {"ts1:" + cur.seedB64, cur.pubSpec("ts9"), ""},
		"published key differs":     {"ts1:" + cur.seedB64, other.pubSpec("ts1"), ""},
		"bad seed":                  {"ts1:short", cur.pubSpec("ts1"), ""},
		"no public keys":            {"ts1:" + cur.seedB64, "", ""},
		"reuses a JWT key":          {"ts1:" + jwt.seedB64, jwt.pubSpec("ts1"), "jwt"},
	}
	for name, c := range cases {
		forbidden := auth.KeySet{}
		if c[2] == "jwt" {
			forbidden["k1"] = jwt.pub
		}
		_, _, err := ParseKeys(c[0], c[1], forbidden)
		if err == nil {
			t.Errorf("%s: accepted", name)
			continue
		}
		if strings.Contains(err.Error(), cur.seedB64) || strings.Contains(err.Error(), jwt.seedB64) {
			t.Errorf("%s: error leaks the seed", name)
		}
	}
	// A retired TrustStay key may stay published for verification, but never a JWT key.
	if _, _, err := ParseKeys("ts1:"+cur.seedB64, cur.pubSpec("ts1")+","+jwt.pubSpec("ts0"), auth.KeySet{"k1": jwt.pub}); err == nil {
		t.Error("JWT public key accepted as a TrustStay verification key")
	}
}
