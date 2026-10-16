// Package mq: tipe pesan dan consumer RabbitMQ. Berkas ini milik A1b;
// koneksi, topologi, publisher, dan runner consumer milik A2-async.
package mq

import (
	"context"
	"errors"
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

// Handler memproses satu pesan. Error biasa = retry; Permanent(err) = DLQ.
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

// Consumer mendeskripsikan satu antrean beserta binding routing key-nya.
type Consumer struct {
	Queue    string
	Bindings []string
	Prefetch int
	Handle   Handler
}
