// Command api serves the VillaSync HTTP API. All configuration comes from env (api_config.go);
// SIGINT/SIGTERM trigger a graceful drain.
package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"golang.org/x/sync/errgroup"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/auth"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/bankaccount"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/catalog"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/cccdvault"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/checkin"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/holdlock"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/members"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/metrics"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/payment"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/pricing"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/ratelimit"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/report"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/server"
)

const (
	shutdownGrace     = 20 * time.Second
	connectTimeout    = 5 * time.Second
	webhookRateLimit  = 120
	webhookRateWindow = time.Minute
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, log)
	stop()
	if err != nil {
		log.Error("api exited", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, log *slog.Logger) error {
	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}
	pool, err := openPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	rdb, err := openRedis(ctx, cfg.RedisURL)
	if err != nil {
		return err
	}
	defer closeRedis(rdb, log)

	m := metrics.New()
	router, err := buildRouter(ctx, cfg, pool, rdb, log, m)
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		log.InfoContext(gctx, "api listening", "addr", ln.Addr().String(), "env", cfg.Env,
			"webhook_strict_time", cfg.WebhookStrictTime)
		return server.Serve(gctx, server.NewHTTPServer(gctx, cfg.ListenAddr, router, log), ln, shutdownGrace)
	})
	if cfg.MetricsAddr != "" {
		mln, err := lc.Listen(ctx, "tcp", cfg.MetricsAddr)
		if err != nil {
			return fmt.Errorf("metrics listen: %w", err)
		}
		g.Go(func() error {
			log.InfoContext(gctx, "metrics listening", "addr", mln.Addr().String())
			return server.Serve(gctx, server.NewHTTPServer(gctx, cfg.MetricsAddr, metricsRouter(m), log), mln, shutdownGrace)
		})
	}
	return g.Wait()
}

func buildRouter(ctx context.Context, cfg apiConfig, pool *pgxpool.Pool, rdb *redis.Client, log *slog.Logger, m *metrics.Metrics) (http.Handler, error) {
	vault, err := cccdvault.LoadCipherFromEnv()
	if err != nil {
		return nil, fmt.Errorf("cccd vault: %w", err)
	}
	channelCipher, err := payment.LoadChannelKeyCipherFromEnv()
	if err != nil {
		return nil, fmt.Errorf("payos channel cipher: %w", err)
	}
	locker := holdlock.NewDualTTLLocker(rdb, cfg.Env)
	if err := recoverActiveHolds(ctx, pool, locker, log); err != nil {
		return nil, err
	}
	denylist := auth.NewDenylist(rdb, cfg.Env)
	login, loginGuard, err := authRoutes(cfg, pool, rdb, denylist, log, m)
	if err != nil {
		return nil, fmt.Errorf("auth routes: %w", err)
	}
	trustAPI, trustPublic, publicGuard := trustStayRoutes(cfg, pool, rdb, log, m)
	whLimiter := ratelimit.NewFixedWindow(rdb, cfg.Env, "webhook", webhookRateLimit, webhookRateWindow)
	whClientIP := ratelimit.NewClientIP(cfg.TrustedProxies)
	whGuard := func(next http.Handler) http.Handler { return ratelimit.Middleware(whLimiter, whClientIP, log, next, m) }
	router := server.NewRouter(server.RouterConfig{
		Verifier: auth.NewVerifier(cfg.Keys),
		Log:      log,
		API: append([]server.Registrar{
			auth.NewMeHandler(log),
			payment.NewHoldCreateHandler(pool, locker, log, payment.WithHoldConflictMetrics(m)),
			payment.NewHoldCancelHandler(pool, locker, log),
			payment.NewHoldPaymentQRHandler(pool, log),
			payment.NewHoldStatusHandler(pool, log),
			catalog.NewHandler(pool, locker, log),
			members.NewHandler(pool, log),
			members.NewInviteHandler(members.NewInviteStore(pool, rand.Reader), log),
			members.NewInviteListHandler(pool, log),
			members.NewRevokeHandler(pool, log, members.WithSessionDenier(denylist, auth.MaxTokenLifetime)),
			auth.NewSessionRevokeHandler(pool, denylist, log),
			bankaccount.NewHandler(bankaccount.NewStore(pool, rand.Reader), payment.BuildTransferQR, log),
			report.NewHandler(pool, log),
			pricing.NewHandler(pool, log),
			checkin.NewHandler(vault, &checkin.PGStore{DB: pool}, log),
			checkin.NewArrivalsHandler(&checkin.ArrivalStore{DB: pool}, log),
			checkin.NewASMExportHandler(vault, &checkin.ASMExportStore{DB: pool}, log),
		}, trustAPI...),
		Webhooks: []server.Registrar{
			payment.NewDepositWebhookHandler(payment.NewPayOSChannelStore(pool, channelCipher), pool, locker, log, webhookOptions(cfg, m)...),
		},
		WebhookGuard:   whGuard,
		AllowedOrigins: cfg.AllowedOrigins,
		Auth:           login,
		AuthGuard:      loginGuard,
		Public:         trustPublic,
		PublicGuard:    publicGuard,
		AuthObserver:   m,
		Denylist:       denylist,
		Prod:           cfg.Env == "prod",
		HealthCheck:    func(hctx context.Context) error { return checkBackingStores(hctx, pool, rdb) },
	})
	return m.Middleware(router), nil
}

func checkBackingStores(ctx context.Context, pool *pgxpool.Pool, rdb *redis.Client) error {
	if err := pool.Ping(ctx); err != nil {
		return err
	}
	return rdb.Ping(ctx).Err()
}

// metricsRouter serves Prometheus metrics + a health probe on the internal listener.
func metricsRouter(m *metrics.Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", m.Handler())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}
