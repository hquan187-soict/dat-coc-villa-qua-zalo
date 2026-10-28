// Command zaloprobe checks the Zalo Graph `me` contract with a real Mini App access token (U2).
// The token is read from stdin and the secret from ZALO_APP_SECRET, so neither lands in shell
// history; only the shape of the answer is printed (status, error code, id present + length).
//
//	ZALO_APP_SECRET=... zaloprobe < token.txt
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/your-username/villasync-truststay/backend/internal/zalo"
)

const probeTimeout = 10 * time.Second

var errInput = errors.New("zaloprobe: need ZALO_APP_SECRET and one token line on stdin")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Stdin, os.Stdout, os.Getenv)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(ctx context.Context, stdin io.Reader, stdout io.Writer, getenv func(string) string) error {
	secret := getenv("ZALO_APP_SECRET")
	line, err := bufio.NewReader(io.LimitReader(stdin, 8<<10)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read stdin: %w", err)
	}
	token := strings.TrimSpace(line)
	if secret == "" || token == "" {
		return errInput
	}
	base := getenv("ZALO_GRAPH_BASE_URL")
	if base == "" {
		base = "https://graph.zalo.me"
	}
	client, err := zalo.NewGraphClient(base, []byte(secret), &http.Client{Timeout: probeTimeout})
	if err != nil {
		return err
	}
	res, err := client.Probe(ctx, token)
	if err != nil {
		return err
	}
	code := "absent"
	if res.ErrorCode != nil {
		code = fmt.Sprint(*res.ErrorCode)
	}
	verdict := "ok"
	if _, meErr := client.Me(ctx, token); meErr != nil {
		verdict = "rejected"
		if errors.Is(meErr, zalo.ErrZaloUnavailable) {
			verdict = "unexpected_shape"
		}
	}
	_, err = fmt.Fprintf(stdout, "http_status=%d error_code=%s has_id=%t id_len=%d verdict=%s\n",
		res.HTTPStatus, code, res.HasID, res.IDLen, verdict)
	return err
}
