# Eventbemhim: perintah harian. `make help` untuk daftar target.
SHELL := /bin/bash
.DEFAULT_GOAL := help

COMPOSE      ?= docker compose
COMPOSE_TEST ?= docker compose -f docker-compose.yml -f docker-compose.test.yml
GO           ?= go

.PHONY: seed help up down logs ps build test test-go test-web ci e2e dod env-check config-check demo-reset laporan slides

help: ## Tampilkan daftar target
	@awk 'BEGIN{FS=":.*## "} /^[a-zA-Z_-]+:.*## /{printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

up: ## Bangun & jalankan seluruh stack (port 3017 di 127.0.0.1)
	$(COMPOSE) up --build -d

down: ## Hentikan stack (volume data TIDAK dihapus)
	$(COMPOSE) down

logs: ## Ikuti log semua service
	$(COMPOSE) logs -f --tail=200

ps: ## Status semua service termasuk one-shot
	$(COMPOSE) ps -a

build: ## Bangun semua image
	$(COMPOSE) build

test: test-go test-web ## Tes unit kedua modul Go + vitest

test-go:
	cd backend && $(GO) test ./...
	cd absensi && $(GO) test ./...

test-web:
	cd web && npx vitest run

ci: ## Setara CI lokal: vet + test + build web
	cd backend && $(GO) mod verify && $(GO) vet ./... && $(GO) test ./...
	cd absensi && $(GO) mod verify && $(GO) vet ./... && $(GO) test ./...
	cd web && npm ci && npm run build && npx vitest run

seed: ## Isi data demo (idempoten) ke stack yang sedang berjalan
	$(COMPOSE) --profile tools run --rm seed

e2e: ## Uji irisan vertikal terhadap stack berjalan (butuh seed; Tripay sandbox nyata)
	bash scripts/e2e/vertical-slice.sh

dod: ## Cek Definition of Done (tabel D1..D7)
	bash scripts/verify-dod.sh

env-check: ## Daftar kunci .env + panjang nilai (nilai tidak dicetak)
	bash scripts/agent/env-check.sh

config-check: ## Validasi compose tanpa mencetak isi
	$(COMPOSE) config -q
	$(COMPOSE_TEST) config -q
	@echo "config-check: OK"

demo-reset: ## Reset data demo (wajib DEMO_MODE=true CONFIRM=1; placeholder)
	@if [ "$(DEMO_MODE)" != "true" ] || [ "$(CONFIRM)" != "1" ]; then \
		echo "demo-reset ditolak: jalankan 'make demo-reset DEMO_MODE=true CONFIRM=1'"; exit 2; fi
	@echo "demo-reset: belum diimplementasikan (project compose: eventbemhim)"
	@exit 1

laporan: ## Bangun laporan (docs/tools; placeholder)
	@if [ -f docs/tools/build-laporan.mjs ]; then node docs/tools/build-laporan.mjs; \
	else echo "laporan: docs/tools/build-laporan.mjs belum ada"; exit 1; fi

slides: ## Bangun slide (docs/tools; placeholder)
	@if [ -f docs/tools/build-slides.mjs ]; then node docs/tools/build-slides.mjs; \
	else echo "slides: docs/tools/build-slides.mjs belum ada"; exit 1; fi
