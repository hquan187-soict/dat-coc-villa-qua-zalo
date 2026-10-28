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

	"github.com/your-username/villasync-truststay/backend/internal/auth"
	"github.com/your-username/villasync-truststay/backend/internal/bankaccount"
	"github.com/your-username/villasync-truststay/backend/internal/catalog"
	"github.com/your-username/villasync-truststay/backend/internal/cccdvault"
	"github.com/your-username/villasync-truststay/backend/internal/checkin"
	"github.com/your-username/villasync-truststay/backend/internal/holdlock"
	"github.com/your-username/villasync-truststay/backend/internal/members"
	"github.com/your-username/villasync-truststay/backend/internal/metrics"
	"github.com/your-username/villasync-truststay/backend/internal/payment"
	"github.com/your-username/villasync-truststay/backend/internal/pricing"
	"github.com/your-username/villasync-truststay/backend/internal/report"
	"github.com/your-username/villasync-truststay/backend/internal/server"
)

const (
	shutdownGrace  = 20 * time.Second
	connectTimeout = 5 * time.Second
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
	router, err := buildRouter(cfg, pool, rdb, log, m)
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
		log.InfoContext(gctx, "api listening", "addr", ln.Addr().String(), "env", cfg.Env)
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

func buildRouter(cfg apiConfig, pool *pgxpool.Pool, rdb *redis.Client, log *slog.Logger, m *metrics.Metrics) (http.Handler, error) {
	vault, err := cccdvault.LoadVaultFromEnv()
	if err != nil {
		return nil, fmt.Errorf("cccd vault: %w", err)
	}
	channelCipher, err := payment.LoadChannelKeyCipherFromEnv()
	if err != nil {
		return nil, fmt.Errorf("payos channel cipher: %w", err)
	}
	locker := holdlock.NewDualTTLLocker(rdb, cfg.Env)
	login, loginGuard, err := authRoutes(cfg, pool, rdb, log, m)
	if err != nil {
		return nil, fmt.Errorf("auth routes: %w", err)
	}
	trustAPI, trustPublic, publicGuard := trustStayRoutes(cfg, pool, rdb, log, m)
	router := server.NewRouter(server.RouterConfig{
		Verifier: auth.NewVerifier(cfg.Keys),
		Log:      log,
		API: append([]server.Registrar{
			auth.NewMeHandler(log),
			payment.NewHoldCreateHandler(pool, locker, log, payment.WithHoldConflictMetrics(m)),
			payment.NewHoldPaymentQRHandler(pool, log),
			payment.NewHoldStatusHandler(pool, log),
			catalog.NewHandler(pool, locker, log),
			members.NewHandler(pool, log),
			members.NewInviteHandler(members.NewInviteStore(pool, rand.Reader), log),
			members.NewRevokeHandler(pool, log),
			bankaccount.NewHandler(bankaccount.NewStore(pool, rand.Reader), payment.BuildTransferQR, log),
			report.NewHandler(pool, log),
			pricing.NewHandler(pool, log),
			checkin.NewHandler(vault, &checkin.PGStore{DB: pool}, log),
			checkin.NewArrivalsHandler(&checkin.ArrivalStore{DB: pool}, log),
		}, trustAPI...),
		Webhooks: []server.Registrar{
			payment.NewDepositWebhookHandler(payment.NewPayOSChannelStore(pool, channelCipher), pool, locker, log, payment.WithWebhookMetrics(m)),
		},
		AllowedOrigins: cfg.AllowedOrigins,
		Auth:           login,
		AuthGuard:      loginGuard,
		Public:         trustPublic,
		PublicGuard:    publicGuard,
		AuthObserver:   m,
	})
	// Outermost: record http_request_duration_seconds by matched route for every request.
	return m.Middleware(router), nil
}

// metricsRouter serves Prometheus metrics + a health probe on the internal listener (M5).
func metricsRouter(m *metrics.Metrics) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", m.Handler())
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	return mux
}
