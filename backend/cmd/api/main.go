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

	"github.com/your-username/villasync-truststay/backend/internal/auth"
	"github.com/your-username/villasync-truststay/backend/internal/bankaccount"
	"github.com/your-username/villasync-truststay/backend/internal/catalog"
	"github.com/your-username/villasync-truststay/backend/internal/cccdvault"
	"github.com/your-username/villasync-truststay/backend/internal/checkin"
	"github.com/your-username/villasync-truststay/backend/internal/holdlock"
	"github.com/your-username/villasync-truststay/backend/internal/members"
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

	router, err := buildRouter(cfg, pool, rdb, log)
	if err != nil {
		return err
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	log.InfoContext(ctx, "api listening", "addr", ln.Addr().String(), "env", cfg.Env)
	return server.Serve(ctx, server.NewHTTPServer(ctx, cfg.ListenAddr, router, log), ln, shutdownGrace)
}

func buildRouter(cfg apiConfig, pool *pgxpool.Pool, rdb *redis.Client, log *slog.Logger) (http.Handler, error) {
	vault, err := cccdvault.LoadVaultFromEnv()
	if err != nil {
		return nil, fmt.Errorf("cccd vault: %w", err)
	}
	channelCipher, err := payment.LoadChannelKeyCipherFromEnv()
	if err != nil {
		return nil, fmt.Errorf("payos channel cipher: %w", err)
	}
	locker := holdlock.NewDualTTLLocker(rdb, cfg.Env)
	login, loginGuard, err := authRoutes(cfg, pool, rdb, log)
	if err != nil {
		return nil, fmt.Errorf("auth routes: %w", err)
	}
	trustAPI, trustPublic, publicGuard := trustStayRoutes(cfg, pool, rdb, log)
	return server.NewRouter(server.RouterConfig{
		Verifier: auth.NewVerifier(cfg.Keys),
		Log:      log,
		API: append([]server.Registrar{
			auth.NewMeHandler(log),
			payment.NewHoldCreateHandler(pool, locker, log),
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
			payment.NewDepositWebhookHandler(payment.NewPayOSChannelStore(pool, channelCipher), pool, locker, log),
		},
		AllowedOrigins: cfg.AllowedOrigins,
		Auth:           login,
		AuthGuard:      loginGuard,
		Public:         trustPublic,
		PublicGuard:    publicGuard,
	}), nil
}
