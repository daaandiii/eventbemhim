// Package mq: tipe pesan dan consumer RabbitMQ. Berkas ini milik A1b;
// koneksi, topologi, publisher, dan runner consumer milik A2-async.
package mq

import (
	"context"
	"errors"
	"time"
)

// Message adalah pesan yang diterima consumer. Type = routing key (nama event outbox).
type Message struct {
	ID            string
	Type          string
	CorrelationID string
	RequestID     string
	Payload       map[string]any
	Attempt       int
}

// Handler memproses satu pesan. Error biasa = retry; Permanent(err) = DLQ;
// Defer(err, wait) = antrean tunda tanpa memakan jatah percobaan.
type Handler func(ctx context.Context, m Message) error

type permanentError struct{ err error }

func (e *permanentError) Error() string { return "permanent: " + e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

// Permanent menandai error yang tidak boleh di-retry.
func Permanent(err error) error {
	if err == nil {
		return nil
	}
	return &permanentError{err: err}
}

// IsPermanent melaporkan apakah err ditandai Permanent.
func IsPermanent(err error) bool {
	var pe *permanentError
	return errors.As(err, &pe)
}

type deferredError struct {
	err  error
	wait time.Duration
}

func (e *deferredError) Error() string { return "ditunda: " + e.err.Error() }
func (e *deferredError) Unwrap() error { return e.err }

// Defer menandai pesan yang belum boleh diproses (mis. kuota email habis):
// runner menyalinnya ke antrean tunda dengan TTL minimal wait lalu Ack, tanpa
// menaikkan eb-attempt dan tanpa sleep di handler.
func Defer(err error, wait time.Duration) error {
	if err == nil {
		return nil
	}
	return &deferredError{err: err, wait: wait}
}

// DeferWait mengembalikan jeda bila err ditandai Defer.
func DeferWait(err error) (time.Duration, bool) {
	var de *deferredError
	if errors.As(err, &de) {
		return de.wait, true
	}
	return 0, false
}

// IsDeferred melaporkan apakah err ditandai Defer.
func IsDeferred(err error) bool {
	_, ok := DeferWait(err)
	return ok
}

// Consumer mendeskripsikan satu antrean beserta binding routing key-nya.
type Consumer struct {
	Queue    string
	Bindings []string
	Prefetch int
	Handle   Handler
	// LongRetries: percobaan tambahan setelah MaxAttempts lewat antrean tunda
	// terpanjang (LongRetryWait), mis. email saat SMTP terganggu berjam-jam,
	// sebelum pesan ke DLQ. 0 = langsung DLQ (perilaku lama).
	LongRetries int
}
