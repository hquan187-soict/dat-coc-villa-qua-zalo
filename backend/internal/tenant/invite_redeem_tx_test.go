package tenant

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/pashagolub/pgxmock/v4"
)

var redeemHash = bytes.Repeat([]byte{0xAB}, 32)

// Begin -> set user + host 0 + invite hash -> redeem query -> enter host -> member query -> Commit.
func TestWithRedeemTx_Order(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(SetRedeemSQL).WithArgs("5550001", hex.EncodeToString(redeemHash)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(probeSQL).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(SetHostSQL).WithArgs("7").WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectExec(probeSQL).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectCommit()
	err := WithRedeemTx(context.Background(), mock, "5550001", redeemHash, func(ctx context.Context, tx pgx.Tx, enterHost EnterHostFunc) error {
		if err := probe(ctx, tx); err != nil {
			return err
		}
		if err := enterHost(ctx, 7); err != nil {
			return err
		}
		return probe(ctx, tx)
	})
	if err != nil {
		t.Fatalf("WithRedeemTx: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWithRedeemTx_EnterInvalidHostRollsBack(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	mock.ExpectBegin()
	mock.ExpectExec(SetRedeemSQL).WithArgs("u1", hex.EncodeToString(redeemHash)).WillReturnResult(pgxmock.NewResult("SELECT", 1))
	mock.ExpectRollback()
	err := WithRedeemTx(context.Background(), mock, "u1", redeemHash, func(ctx context.Context, _ pgx.Tx, enterHost EnterHostFunc) error {
		return enterHost(ctx, 0)
	})
	if !errors.Is(err, ErrInvalidHostID) {
		t.Fatalf("err = %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWithRedeemTx_InvalidInput_NoBegin(t *testing.T) {
	mock := newMockDB(t)
	defer mock.Close()
	noop := func(context.Context, pgx.Tx, EnterHostFunc) error { return nil }
	if err := WithRedeemTx(context.Background(), mock, "", redeemHash, noop); !errors.Is(err, ErrInvalidUserID) {
		t.Errorf("empty user: %v", err)
	}
	if err := WithRedeemTx(context.Background(), mock, "u1", redeemHash[:31], noop); !errors.Is(err, ErrInvalidInviteHash) {
		t.Errorf("short hash: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
