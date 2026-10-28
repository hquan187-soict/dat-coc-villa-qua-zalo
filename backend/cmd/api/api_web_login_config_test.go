package main

import "testing"

func webEnv(t *testing.T) map[string]string {
	t.Helper()
	env, _ := zaloEnv(t)
	env["ZALO_APP_ID"] = "2882exampleappid"
	env["ADMIN_BASE_URL"] = "https://admin.villasync.vn"
	return env
}

func TestLoadConfig_WebLoginEnabled(t *testing.T) {
	c, err := loadConfig(envOf(webEnv(t)))
	if err != nil || c.WebLogin == nil || c.WebLogin.AppID != "2882exampleappid" ||
		c.WebLogin.AdminURL != "https://admin.villasync.vn" || c.WebLogin.OAuthBaseURL != defaultOAuthBaseURL {
		t.Fatalf("web login = %+v, %v", c.WebLogin, err)
	}
}

func TestLoadConfig_WebLoginDisabledWhenUnset(t *testing.T) {
	env, _ := zaloEnv(t)
	if c, err := loadConfig(envOf(env)); err != nil || c.WebLogin != nil {
		t.Fatalf("web login = %+v, %v", c.WebLogin, err)
	}
}

func TestLoadConfig_WebLoginRejects(t *testing.T) {
	cases := map[string]map[string]string{
		"app id without admin url": {"ADMIN_BASE_URL": ""},
		"admin url without app id": {"ZALO_APP_ID": ""},
		"admin url http in prod":   {"APP_ENV": "prod", "CORS_ALLOWED_ORIGINS": "https://h5.zdn.vn", "ADMIN_BASE_URL": "http://admin.villasync.vn"},
		"admin url with path":      {"ADMIN_BASE_URL": "https://admin.villasync.vn/x"},
		"oauth base with path":     {"ZALO_OAUTH_BASE_URL": "https://oauth.zaloapp.com/v4"},
	}
	for name, over := range cases {
		env := webEnv(t)
		for k, v := range over {
			env[k] = v
		}
		if _, err := loadConfig(envOf(env)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	// Web vars without Zalo login at all -> refused.
	bare := baseEnv()
	bare["ZALO_APP_ID"] = "appid"
	bare["ADMIN_BASE_URL"] = "https://admin.villasync.vn"
	if _, err := loadConfig(envOf(bare)); err == nil {
		t.Error("web login without zalo login accepted")
	}
}
