package checkin

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/hquan187-soict/villasync-truststay/backend/internal/asmexport"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/httpjson"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/inventory"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/tenant"
	"github.com/hquan187-soict/villasync-truststay/backend/internal/vntime"
)

const maxExportDays = 366

// Decrypter opens a stored CCCD blob and the sealed ASM profile; satisfied by *cccdvault.Vault
// and *cccdvault.MultiVault.
type Decrypter interface {
	Decrypt(blob []byte) (string, error)
	OpenProfile(blob []byte) ([]byte, error)
}

type exportReader interface {
	CheckedIn(ctx context.Context, hostID int64, from, to string) ([]exportRow, error)
}

// ASMExportHandler serves GET /api/checkins/export?from&to (RoleHost): streams the 15-column ASM
// Excel for checked-in guests in the range. The file is built in RAM and never written to disk
// (NĐ 356/2025). The CCCD number is decrypted only to fill column 7 and is never logged.
type ASMExportHandler struct {
	vault Decrypter
	store exportReader
	log   *slog.Logger
	now   func() time.Time // injectable so the 23:00 ICT cutoff is testable at any wall-clock hour
}

func NewASMExportHandler(vault Decrypter, store exportReader, log *slog.Logger) *ASMExportHandler {
	return &ASMExportHandler{vault: vault, store: store, log: log, now: time.Now}
}

func (h *ASMExportHandler) Register(mux *http.ServeMux) {
	mux.Handle("GET /api/checkins/export", h)
}

func (h *ASMExportHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, ok := tenant.CallerFromContext(r.Context())
	if !ok {
		httpjson.Error(w, r, h.log, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !c.Is(tenant.RoleHost) {
		httpjson.Error(w, r, h.log, http.StatusForbidden, "forbidden")
		return
	}
	from, to, code := parseExportRange(r)
	if code != "" {
		httpjson.Error(w, r, h.log, http.StatusBadRequest, code)
		return
	}
	// The stay must be notified the same day, before 23:00 Vietnam time (Luật Cư trú 68/2020
	// Điều 30). Historical exports (to strictly before today ICT) remain downloadable at any hour;
	// exports covering today or future dates enforce the 23:00 ICT cutoff.
	now := h.now()
	if to >= vntime.Today(now) {
		if err := asmexport.ValidateExportTime(now); err != nil {
			h.log.WarnContext(r.Context(), "asm export refused", "host_id", c.HostID,
				"status", http.StatusConflict, "reason", "export_deadline_passed")
			httpjson.Error(w, r, h.log, http.StatusConflict, "export_deadline_passed")
			return
		}
	}
	rows, err := h.store.CheckedIn(r.Context(), c.HostID, from, to)
	if errors.Is(err, ErrExportTooLarge) {
		h.log.WarnContext(r.Context(), "asm export refused", "host_id", c.HostID,
			"status", http.StatusRequestEntityTooLarge, "reason", "too_many_rows", "from", from, "to", to)
		httpjson.Error(w, r, h.log, http.StatusRequestEntityTooLarge, "too_many_rows")
		return
	}
	if err != nil {
		h.log.ErrorContext(r.Context(), "asm export query failed", "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	buf, err := h.build(r.Context(), rows)
	if err != nil {
		// Decrypt failure = tampered/mis-keyed ciphertext. Log carries no CCCD/name.
		h.log.ErrorContext(r.Context(), "asm export build failed", "status", http.StatusInternalServerError, "error", err)
		httpjson.Write(w, r, h.log, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}

	h.log.InfoContext(r.Context(), "asm export", "host_id", c.HostID, "count", len(rows), "from", from, "to", to)
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="asm_%s_%s.xlsx"`, from, to))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	if _, err := w.Write(buf.Bytes()); err != nil {
		h.log.WarnContext(r.Context(), "asm export write failed", "error", err)
	}
}

// build decrypts each row's CCCD and ASM profile in RAM and renders the workbook into a buffer.
func (h *ASMExportHandler) build(ctx context.Context, rows []exportRow) (*bytes.Buffer, error) {
	// An unreadable profile blob degrades 4 cells to blank; it is logged (row index only, never a
	// field value) so a mis-keyed rotation is visible instead of silent.
	onProfileError := func(index int, err error) {
		h.log.WarnContext(ctx, "asm export profile unreadable", "row", index, "error", err)
	}
	records, err := asmRecords(rows, h.vault, onProfileError)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := asmexport.WriteXLSX(&buf, asmexport.BuildRows(records)); err != nil {
		return nil, err
	}
	return &buf, nil
}

func roomLabel(mask int64) string {
	idx := inventory.RoomIndexes(uint64(mask))
	parts := make([]string, len(idx))
	for i, n := range idx {
		parts[i] = strconv.Itoa(n + 1)
	}
	return strings.Join(parts, ",")
}

// parseExportRange validates from <= to within maxExportDays inclusive (Vietnam calendar days).
func parseExportRange(r *http.Request) (from, to, code string) {
	v := r.URL.Query()
	f, okF := vntime.ParseDay(v.Get("from"))
	t, okT := vntime.ParseDay(v.Get("to"))
	if !okF || !okT || t.Before(f) || t.After(f.AddDate(0, 0, maxExportDays-1)) {
		return "", "", "invalid_range"
	}
	return v.Get("from"), v.Get("to"), ""
}
