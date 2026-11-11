package main

import (
	"log/slog"
	"net/http"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/server"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/zalo"
)

// webLoginRoutes wires the Host admin OAuth flow. Cookies are Secure except in dev
// (http admin origin): the __Host- / __Secure- name prefixes need https.
func webLoginRoutes(cfg apiConfig, pool *pgxpool.Pool, rdb *redis.Client, graph *zalo.GraphClient, memberStore *members.MembershipStore, denylist auth.DenySetter, log *slog.Logger) ([]server.Registrar, error) {
	oauth, err := zalo.NewOAuthClient(cfg.WebLogin.OAuthBaseURL, cfg.WebLogin.AppID, cfg.ZaloLogin.AppSecret, &http.Client{Timeout: graphTimeout})
	if err != nil {
		return nil, err
	}
	secure := cfg.Env == "prod" || hasHTTPS(cfg.WebLogin.AdminURL)
	sessions := auth.NewWebSessionStore(pool)
	states := auth.NewOAuthStateStore(rdb, cfg.Env)
	oauthHandler := auth.NewWebOAuthHandler(auth.WebOAuthDeps{
		OAuth: oauth, Identity: graph, Members: memberStore, Sessions: sessions, States: states,
		AppID: cfg.WebLogin.AppID, AuthorizeURL: cfg.WebLogin.OAuthBaseURL + "/v4/permission",
		RedirectURI: cfg.WebLogin.AdminURL + "/auth/zalo/web/callback", AdminURL: cfg.WebLogin.AdminURL,
		Secure: secure, Log: log,
	})
	sessionHandler := auth.NewWebSessionHandler(sessions, cfg.ZaloLogin.Issuer, memberStore, denylist, []string{cfg.WebLogin.AdminURL}, secure, log)
	return []server.Registrar{oauthHandler, sessionHandler}, nil
}

func hasHTTPS(origin string) bool { return len(origin) >= 8 && origin[:8] == "https://" }
