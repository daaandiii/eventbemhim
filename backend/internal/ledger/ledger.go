// Package ledger adalah buku kas org yang append-only (docs/PLAN.md §4b, §5):
// pemasukan tiket, fee, sponsor, pengeluaran, dan refund. Koreksi selalu lewat
// entri pembalik (reverses_entry_id); tabel ditolak UPDATE/DELETE oleh trigger
// dan REVOKE. Fungsi Insert/Reverse dipakai paket payment di dalam tx-nya.
package ledger

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/daaandiii/eventbemhim/backend/internal/db"
)

// Arah dan jenis entri (CHECK di 00030 dan 00093).
const (
	DirIn  = "in"
	DirOut = "out"

	KindTicketIncome = "ticket_income"
	KindFee          = "fee"
	KindSponsor      = "sponsor"
	KindExpense      = "expense"
	KindRefund       = "refund"
	// KindPayout: dana diserahkan ke bendahara org (setor ke bendahara, arah keluar).
	// Bukan biaya kegiatan; LPJ menghitung neto kegiatan sebelum payout.
	KindPayout = "payout"

	SourcePayment  = "payment"
	SourceRefund   = "refund"
	SourceManual   = "manual"
	SourceReversal = "reversal"
)

// Sumber dana payout (ledger_entries.funds_source, 00093).
const (
	// FundsMerchant: dari saldo merchant Tripay yang menampung pembayaran online.
	FundsMerchant = "merchant"
	// FundsManual: dari uang tunai/transfer yang diterima langsung oleh panitia.
	FundsManual = "manual"
)

// Entry adalah satu entri ledger yang akan ditulis.
type Entry struct {
	OrgID           string
	EventID         string // kosong = tingkat org
	Amount          int64  // selalu > 0; arah lewat Direction
	Direction       string
	Kind            string
	SourceType      string
	SourceID        string
	ReversesEntryID string
	Description     string
	CreatedBy       string // user id; kosong = sistem
	OccurredAt      time.Time
	// FundsSource wajib untuk payout (dan pembaliknya), kosong untuk jenis lain.
	FundsSource string
}

// ErrInvalid dikembalikan bila entri tidak valid.
var ErrInvalid = errors.New("ledger: entri tidak valid")

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ValidFundsSource melaporkan sumber dana payout yang dikenal.
func ValidFundsSource(s string) bool { return s == FundsMerchant || s == FundsManual }

func (e Entry) validate() error {
	switch {
	case e.OrgID == "", e.Amount <= 0, e.SourceType == "", e.SourceID == "":
		return ErrInvalid
	case e.Direction != DirIn && e.Direction != DirOut:
		return ErrInvalid
	case e.FundsSource != "" && !ValidFundsSource(e.FundsSource):
		return ErrInvalid
	}
	switch e.Kind {
	case KindTicketIncome, KindFee, KindSponsor, KindExpense, KindRefund:
		return nil
	case KindPayout:
		if e.FundsSource == "" {
			return ErrInvalid
		}
		return nil
	}
	return ErrInvalid
}

// Insert menulis entri di tx. inserted false bila entri dengan (kind,
// source_type, source_id) atau reverses_entry_id yang sama sudah ada
// (idempoten: callback ulang tidak menggandakan ledger).
func Insert(ctx context.Context, tx *db.Tx, e Entry) (id string, inserted bool, err error) {
	if err := e.validate(); err != nil {
		return "", false, err
	}
	occurred := e.OccurredAt
	if occurred.IsZero() {
		occurred = time.Now()
	}
	err = tx.QueryRow(ctx, `INSERT INTO ledger_entries
		(org_id, event_id, amount, direction, kind, source_type, source_id, reverses_entry_id, description, occurred_at, created_by, funds_source)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8::uuid, $9, $10, $11::uuid, $12)
		ON CONFLICT DO NOTHING
		RETURNING id::text`,
		e.OrgID, nullable(e.EventID), e.Amount, e.Direction, e.Kind, e.SourceType, e.SourceID,
		nullable(e.ReversesEntryID), e.Description, occurred, nullable(e.CreatedBy), nullable(e.FundsSource)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("ledger insert: %w", err)
	}
	return id, true, nil
}

// Stored adalah entri yang sudah tersimpan.
type Stored struct {
	ID              string    `json:"id"`
	OrgID           string    `json:"org_id"`
	EventID         *string   `json:"event_id"`
	EventTitle      *string   `json:"event_title,omitempty"`
	Amount          int64     `json:"amount"`
	Direction       string    `json:"direction"`
	Kind            string    `json:"kind"`
	SourceType      string    `json:"source_type"`
	SourceID        string    `json:"source_id"`
	ReversesEntryID *string   `json:"reverses_entry_id"`
	ReversedBy      *string   `json:"reversed_by,omitempty"`
	Description     string    `json:"description"`
	OccurredAt      time.Time `json:"occurred_at"`
	CreatedAt       time.Time `json:"created_at"`
	// FundsSource: sumber dana payout (merchant | manual); kosong untuk jenis lain.
	FundsSource *string `json:"funds_source,omitempty"`
}

// Find mencari entri berdasarkan (kind, source_type, source_id).
func Find(ctx context.Context, tx *db.Tx, kind, sourceType, sourceID string) (*Stored, error) {
	var s Stored
	err := tx.QueryRow(ctx, `SELECT id::text, org_id::text, event_id::text, amount, direction, kind, source_type,
			source_id, reverses_entry_id::text, description, occurred_at, created_at
		FROM ledger_entries WHERE kind = $1 AND source_type = $2 AND source_id = $3`,
		kind, sourceType, sourceID).Scan(&s.ID, &s.OrgID, &s.EventID, &s.Amount, &s.Direction, &s.Kind,
		&s.SourceType, &s.SourceID, &s.ReversesEntryID, &s.Description, &s.OccurredAt, &s.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("ledger find: %w", err)
	}
	return &s, nil
}

// RecordRefund menulis entri refund (keluar) yang membalik pemasukan tiket
// payment terkait. Idempoten per refund. Mengembalikan id entri baru atau ""
// bila sudah pernah dicatat.
func RecordRefund(ctx context.Context, tx *db.Tx, refundID, paymentID string, amount int64, createdBy, note string) (string, error) {
	income, err := Find(ctx, tx, KindTicketIncome, SourcePayment, paymentID)
	if err != nil {
		return "", err
	}
	if income == nil {
		return "", fmt.Errorf("ledger: pemasukan payment %s tidak ditemukan", paymentID)
	}
	eventID := ""
	if income.EventID != nil {
		eventID = *income.EventID
	}
	desc := "Refund tiket"
	if note != "" {
		desc = "Refund tiket: " + note
	}
	id, _, err := Insert(ctx, tx, Entry{
		OrgID: income.OrgID, EventID: eventID, Amount: amount, Direction: DirOut, Kind: KindRefund,
		SourceType: SourceRefund, SourceID: refundID, ReversesEntryID: income.ID, Description: desc, CreatedBy: createdBy,
	})
	return id, err
}
