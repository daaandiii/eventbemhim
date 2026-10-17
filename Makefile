# Eventbemhim: perintah harian. `make help` untuk daftar target.
SHELL := /bin/bash
.DEFAULT_GOAL := help

COMPOSE      ?= docker compose
COMPOSE_TEST ?= docker compose -f docker-compose.yml -f docker-compose.test.yml
GO           ?= go

ART          := artifacts

.PHONY: seed help up down logs ps build test test-go test-web test-integration test-summary ci e2e dod env-check config-check \
	demo-reset demo-seed demo-accounts demo-check demo-guard-test report-metrics laporan slides

help: ## Tampilkan daftar target
	@awk 'BEGIN{FS=":.*## "} /^[a-zA-Z0-9_-]+:.*## /{printf "  %-14s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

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

test: ## Tes unit kedua modul Go + vitest; JSON + coverprofile ke artifacts/ (nama sesuai docs/tools/metrics.mjs)
	@mkdir -p $(ART); rc=0; \
	$(MAKE) --no-print-directory test-go || rc=1; \
	$(MAKE) --no-print-directory test-web || rc=1; \
	$(MAKE) --no-print-directory test-summary; exit $$rc

test-go: ## go test -json -coverprofile backend + absensi -> artifacts/go-test-*.json, cover-*.out
	@mkdir -p $(ART); rc=0; \
	(cd backend && $(GO) test -json -coverprofile=../$(ART)/cover-backend.out ./... > ../$(ART)/go-test-backend.json) || rc=1; \
	(cd absensi && $(GO) test -json -coverprofile=../$(ART)/cover-absensi.out ./... > ../$(ART)/go-test-absensi.json) || rc=1; \
	exit $$rc

test-web: ## vitest -> artifacts/vitest.json + tes JS pemindai absensi (node --test)
	@mkdir -p $(ART)
	cd web && npx vitest run --reporter=default --reporter=json --outputFile.json=../$(ART)/vitest.json
	node --test absensi/web/tests/*.test.mjs

test-integration: ## Tes integrasi Go (testcontainers, lewat heavy.sh) -> artifacts/go-test-integration-*.json
	@mkdir -p $(ART); rc=0; \
	(cd backend && bash ../scripts/agent/heavy.sh $(GO) test -tags integration -count=1 -json \
		-coverprofile=../$(ART)/cover-integration-backend.out ./... > ../$(ART)/go-test-integration-backend.json) || rc=1; \
	(cd absensi && bash ../scripts/agent/heavy.sh $(GO) test -tags integration -count=1 -json \
		-coverprofile=../$(ART)/cover-integration-absensi.out ./... > ../$(ART)/go-test-integration-absensi.json) || rc=1; \
	$(MAKE) --no-print-directory test-summary; exit $$rc

test-summary: ## Ringkas hasil JSON tes di artifacts/
	@for f in $(ART)/go-test-*.json; do \
		[ -s "$$f" ] || continue; \
		jq -rs --arg f "$$f" '[.[] | select(.Test != null and (.Test | contains("/") | not))] as $$t | \
			"\($$f): \([$$t[] | select(.Action == "pass")] | length) lulus, \([$$t[] | select(.Action == "fail")] | length) gagal, \([$$t[] | select(.Action == "skip")] | length) dilewati"' "$$f"; \
	done; \
	[ -s $(ART)/vitest.json ] && jq -r '"$(ART)/vitest.json: \(.numPassedTests) lulus, \(.numFailedTests) gagal"' $(ART)/vitest.json || echo "$(ART)/vitest.json: tidak ada"

ci: ## Setara CI lokal: gofmt + vet + test + lint & build web
	@fmt="$$(cd backend && gofmt -l . ; cd ../absensi && gofmt -l .)"; \
		if [ -n "$$fmt" ]; then echo "gofmt perlu dijalankan:"; echo "$$fmt"; exit 1; fi
	cd backend && $(GO) mod verify && $(GO) vet ./... && $(GO) test ./...
	cd absensi && $(GO) mod verify && $(GO) vet ./... && $(GO) test ./...
	cd web && npm ci && npm run lint && npm run build && npx vitest run
	node --test absensi/web/tests/*.test.mjs

seed: ## Isi data demo (idempoten) ke stack berjalan; hanya instans demo (DEMO_MODE=true, host lokal/.demo-host)
	@COMPOSE="$(COMPOSE)" bash scripts/demo/seed.sh --seed-only

e2e: ## Irisan vertikal + alur email (+ Playwright bila ada) terhadap stack berjalan; ringkasan JSON ke artifacts/
	@mkdir -p $(ART); rc=0; \
	bash scripts/e2e/vertical-slice.sh 2>&1 | tee $(ART)/e2e-vertical-slice.log; rc=$${PIPESTATUS[0]}; \
	jq -n --arg s "$$(grep -E '^Ringkasan:' $(ART)/e2e-vertical-slice.log | tail -1)" --argjson rc $$rc --arg at "$$(date -u +%FT%TZ)" \
		'{suite:"vertical-slice", exit:$$rc, summary:$$s, at:$$at}' > $(ART)/e2e-vertical-slice.json; \
	bash scripts/e2e/email-flows.sh 2>&1 | tee $(ART)/email-flows.log; [ "$${PIPESTATUS[0]}" = 0 ] || rc=1; \
	if ls web/playwright.config.* >/dev/null 2>&1; then \
		(cd web && npx playwright test --reporter=json > ../$(ART)/playwright.json) || rc=1; \
	else echo "playwright: web/playwright.config.* belum ada (dilewati)"; fi; \
	exit $$rc

dod: ## Cek Definition of Done (tabel D1..D7)
	bash scripts/verify-dod.sh

env-check: ## Daftar kunci .env + panjang nilai (nilai tidak dicetak)
	bash scripts/agent/env-check.sh

config-check: ## Validasi compose tanpa mencetak isi
	$(COMPOSE) config -q
	$(COMPOSE_TEST) config -q
	@echo "config-check: OK"

demo-reset: ## Reset data demo (DESTRUKTIF, mesin demo saja; wajib DEMO_MODE=true CONFIRM=<nama host>; cadangan otomatis)
	@DEMO_MODE="$(DEMO_MODE)" CONFIRM="$(CONFIRM)" DRY_RUN="$(DRY_RUN)" DEMO_EVENT_HOURS="$(or $(DEMO_EVENT_HOURS),8)" \
		COMPOSE="$(COMPOSE)" bash scripts/demo/reset.sh

demo-seed: ## Seed demo (idempoten) + gerbang Event A + self-check, tanpa reset
	@bash scripts/demo/seed.sh

demo-accounts: ## Cetak email akun demo (sandi: lihat DEMO_PASSWORD di .env)
	@bash scripts/demo/accounts.sh

demo-check: ## Gerbang Event A + self-check angka demo lewat API (longgar untuk stack bersama)
	@bash scripts/demo/post-seed.sh --lenient

demo-guard-test: ## Uji jalur penolakan pagar seed/demo-reset dengan compose tiruan (tanpa docker, tanpa reset)
	@bash scripts/demo/guard_test.sh

report-metrics: ## Segarkan docs/laporan/metrics.json dari artifacts/ (jalankan make test/e2e dulu)
	@if jq -e '.scripts.metrics' docs/tools/package.json >/dev/null 2>&1; then npm --prefix docs/tools run metrics; \
	else echo "report-metrics: skrip metrics belum ada di docs/tools"; exit 1; fi

laporan: ## Bangun laporan DOCX/PDF (npm --prefix docs/tools run build:laporan)
	@if [ -f docs/tools/build-laporan.mjs ]; then npm --prefix docs/tools run build:laporan; \
	else echo "laporan: docs/tools/build-laporan.mjs belum ada"; exit 1; fi

slides: ## Bangun slide PPTX (npm --prefix docs/tools run build:slides)
	@if [ -f docs/tools/build-slides.mjs ]; then npm --prefix docs/tools run build:slides; \
	else echo "slides: docs/tools/build-slides.mjs belum ada"; exit 1; fi
