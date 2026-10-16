//go:build tools

// Package tools mem-front-load semua pustaka yang di-pin (docs/PLAN.md, kontrak M0)
// supaya go.mod dan go.sum lengkap sejak awal. Berkas ini tidak pernah ikut build.
package tools

import (
	_ "github.com/boombuler/barcode"
	_ "github.com/boombuler/barcode/qr"
	_ "github.com/coreos/go-oidc/v3/oidc"
	_ "github.com/go-chi/chi/v5"
	_ "github.com/go-chi/httprate"
	_ "github.com/golang-jwt/jwt/v5"
	_ "github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/pressly/goose/v3"
	_ "github.com/prometheus/client_golang/prometheus"
	_ "github.com/rabbitmq/amqp091-go"
	_ "github.com/signintech/gopdf"
	_ "github.com/testcontainers/testcontainers-go"
	_ "github.com/wneessen/go-mail"
	_ "golang.org/x/crypto/argon2"
	_ "golang.org/x/oauth2"
)
