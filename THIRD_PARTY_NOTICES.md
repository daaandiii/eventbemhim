# Pemberitahuan pihak ketiga (Third-Party Notices)

EventBEMHIM memakai perangkat lunak, font, dan image kontainer pihak ketiga berikut. Daftar ini dibuat dari `backend/go.mod`, `absensi/go.mod` (modul yang benar-benar ditautkan ke biner produksi, lewat `go list -deps`), `web/package.json` beserta `package.json` paket yang terpasang di `node_modules`, berkas `LICENSE`/`NOTICE` di module cache Go, dan berkas yang dibundel di `absensi/web/static/vendor/` serta `backend/internal/certificate/assets/fonts/`. Diperiksa 17-10-2026.

Setiap komponen tetap tunduk pada lisensinya sendiri. Teks lengkap lisensi standar: [MIT](https://spdx.org/licenses/MIT.html), [Apache-2.0](https://www.apache.org/licenses/LICENSE-2.0), [BSD-2-Clause](https://spdx.org/licenses/BSD-2-Clause.html), [BSD-3-Clause](https://spdx.org/licenses/BSD-3-Clause.html), [ISC](https://spdx.org/licenses/ISC.html), [OFL-1.1](https://openfontlicense.org), [MPL-2.0](https://www.mozilla.org/MPL/2.0/), [PostgreSQL](https://www.postgresql.org/about/licence/).

## 1. Dibundel di UI pemindai absensi (`absensi/web/static`)

Di-host sendiri, tanpa CDN. Rincian versi dan checksum di `absensi/web/static/vendor/NOTICE.txt`.

| Komponen | Versi | Lisensi | Hak cipta | Berkas lisensi di repo |
|---|---|---|---|---|
| barcode-detector (ponyfill BarcodeDetector) | 3.2.2 | MIT | Copyright (c) 2023 Ze-Zheng Wu | `absensi/web/static/vendor/barcode-detector-3.2.2/LICENSE` |
| zxing-wasm (`zxing_reader.wasm`) | 3.1.3 | MIT | Copyright (c) 2023 Ze-Zheng Wu | `absensi/web/static/vendor/zxing-wasm-3.1.3/LICENSE` |
| zxing-cpp (dikompilasi di dalam `zxing_reader.wasm`) | commit `a17fd9dc65d6` | Apache-2.0 | The ZXing authors | `absensi/web/static/vendor/zxing-wasm-3.1.3/LICENSE-zxing-cpp-Apache-2.0.txt` |
| Atkinson Hyperlegible Next (woff2 400, 700) | Fontsource 5.2.7 | OFL-1.1 | Copyright 2020-2024 The Atkinson Hyperlegible Next Project Authors | `absensi/web/static/fonts/OFL.txt` |

Catatan: pembungkus zxing-wasm berlisensi MIT, sedangkan pustaka pemindai zxing-cpp di dalam berkas WebAssembly berlisensi Apache-2.0. Keduanya disertakan.

## 2. Font sertifikat PDF (`backend/internal/certificate/assets/fonts`)

Tertanam di biner `worker` dan `api` untuk merender sertifikat. Teks OFL lengkap: `backend/internal/certificate/assets/fonts/OFL.txt`.

| Font | Berkas | Lisensi | Hak cipta |
|---|---|---|---|
| Bricolage Grotesque | `BricolageGrotesque-Bold.ttf`, `BricolageGrotesque-ExtraBold.ttf` | OFL-1.1 | Copyright 2022 The Bricolage Grotesque Project Authors (https://github.com/ateliertriay/bricolage) |
| Atkinson Hyperlegible Next | `AtkinsonHyperlegibleNext-Regular.ttf`, `AtkinsonHyperlegibleNext-Bold.ttf` | OFL-1.1 | Copyright 2020-2024 The Atkinson Hyperlegible Next Project Authors (https://github.com/googlefonts/atkinson-hyperlegible-next) |
| Atkinson Hyperlegible Mono | `AtkinsonHyperlegibleMono-Regular.ttf` | OFL-1.1 | Copyright 2020-2024 The Atkinson Hyperlegible Mono Project Authors (https://github.com/googlefonts/atkinson-hyperlegible-next-mono) |

## 3. Dibundel di SPA web (`web`, dependencies runtime)

| Paket | Versi | Lisensi | Hak cipta |
|---|---|---|---|
| @fontsource/bricolage-grotesque | 5.3.0 | OFL-1.1 | Copyright 2022 The Bricolage Grotesque Project Authors |
| @fontsource/atkinson-hyperlegible-next | 5.3.0 | OFL-1.1 | Copyright 2020-2024 The Atkinson Hyperlegible Next Project Authors |
| @fontsource/atkinson-hyperlegible-mono | 5.3.0 | OFL-1.1 | Copyright 2020-2024 The Atkinson Hyperlegible Mono Project Authors |
| react, react-dom, react-is | 19.3.1 | MIT | Copyright (c) Meta Platforms, Inc. and affiliates |
| react-router | 8.4.0 | MIT | Copyright (c) React Training LLC 2015-2019 |
| @tanstack/react-query | 5.104.3 | MIT | Copyright (c) 2021-present Tanner Linsley |
| radix-ui | 1.8.1 | MIT | Copyright (c) 2022 WorkOS |
| react-hook-form | 7.90.0 | MIT | Copyright (c) 2019-present Beier (Bill) Luo |
| @hookform/resolvers | 5.9.1 | MIT | Copyright (c) 2019-present Beier (Bill) Luo |
| zod | 4.6.7 | MIT | Copyright (c) 2025 Colin McDonnell |
| recharts | 3.10.1 | MIT | Copyright (c) 2015-present recharts |
| qrcode.react | 4.2.0 | ISC | Copyright (c) 2015, Paul O'Shannessy |
| openapi-fetch | 0.17.0 | MIT | Copyright (c) 2023 Drew Powers |
| @phosphor-icons/react | 2.1.10 | MIT | Copyright (c) 2020 Phosphor Icons |
| class-variance-authority | 0.7.1 | Apache-2.0 | Copyright 2022 Joe Bell |
| cn | 0.5.0 | MIT | Copyright (c) 2026 shadcn |
| tw-animate-css | 1.4.0 | MIT | Copyright (c) 2025 Wombosvideo |
| tailwindcss (CSS hasil build, termasuk preflight) | 4.3.3 | MIT | Copyright (c) Tailwind Labs, Inc. |

Dependensi transitif npm mengikuti `web/package-lock.json`. Daftar lengkapnya dapat dibangkitkan dengan `cd web && npx license-checker --production --summary` (alat tidak dipasang di repo).

## 4. Modul Go yang ditautkan ke biner produksi

Biner `api`, `worker`, `seed`, `tripaysim` (modul `backend`) dan `absensi` (modul `absensi`), dibangun dengan Go 1.27.2. Pustaka standar Go: BSD-3-Clause, Copyright 2009 The Go Authors.

| Modul | Versi | Lisensi | Hak cipta |
|---|---|---|---|
| github.com/go-chi/chi/v5 | v5.5.0 | MIT | Copyright (c) 2015-present Peter Kieltyka, Google Inc. |
| github.com/go-chi/httprate | v0.16.1 | MIT | Copyright (c) 2015-present Peter Kieltyka |
| github.com/jackc/pgx/v5 | v5.11.0 | MIT | Copyright (c) 2013-2021 Jack Christensen |
| github.com/jackc/puddle/v2 | v2.2.3 | MIT | Copyright (c) 2018 Jack Christensen |
| github.com/jackc/pgpassfile | v1.0.0 | MIT | Copyright (c) 2019 Jack Christensen |
| github.com/jackc/pgservicefile | v0.0.0-20240606120523-5a60cdf6a761 | MIT | Copyright (c) 2020 Jack Christensen |
| github.com/pressly/goose/v3 | v3.29.0 | MIT | Copyright (c) 2012 Liam Staskawicz; (c) 2016 Vojtech Vitek; (c) 2021 Michael Fridman, Vojtech Vitek |
| github.com/mfridman/interpolate | v0.0.2 | MIT | Copyright (c) 2014-2017 Buildkite Pty Ltd |
| github.com/sethvargo/go-retry | v0.5.0 | Apache-2.0 | Seth Vargo |
| go.uber.org/multierr | v1.11.0 | MIT | Copyright (c) 2017-2021 Uber Technologies, Inc. |
| github.com/coreos/go-oidc/v3 | v3.21.0 | Apache-2.0 | Copyright 2014 CoreOS, Inc. (lihat NOTICE di bawah) |
| github.com/go-jose/go-jose/v4 | v4.1.4 | Apache-2.0 | go-jose authors, Square, Inc. |
| github.com/golang-jwt/jwt/v5 | v5.3.1 | MIT | Copyright (c) 2012 Dave Grijalva, (c) 2021 golang-jwt maintainers |
| github.com/rabbitmq/amqp091-go | v1.15.0 | BSD-2-Clause | Copyright (c) 2021 VMware, Inc. or its affiliates; Copyright (c) 2012-2021 Sean Treadway, SoundCloud Ltd. |
| github.com/prometheus/client_golang | v1.25.0 | Apache-2.0 | Copyright 2012-2015 The Prometheus Authors (lihat NOTICE) |
| github.com/prometheus/client_model | v0.6.3 | Apache-2.0 | Copyright 2012-2015 The Prometheus Authors (lihat NOTICE) |
| github.com/prometheus/common | v0.72.0 | Apache-2.0 | Copyright 2015 The Prometheus Authors (lihat NOTICE) |
| github.com/beorn7/perks | v1.0.1 | MIT | Copyright (C) 2013 Blake Mizerany |
| github.com/cespare/xxhash/v2 | v2.3.0 | MIT | Copyright (c) 2016 Caleb Spare |
| github.com/munnerz/goautoneg | v0.0.0-20191010083416-a7dc8b61c822 | BSD-3-Clause | Copyright (c) 2011, Open Knowledge Foundation Ltd. |
| google.golang.org/protobuf | v1.36.12 | BSD-3-Clause | Copyright (c) 2018 The Go Authors |
| github.com/signintech/gopdf | v0.38.2 | MIT | Copyright (c) 2015 signintech |
| github.com/phpdave11/gofpdi | v1.0.14-0.20211212211723-1f10f9844311 | MIT | Copyright (c) 2019-2020 David Barnes |
| github.com/pkg/errors | v0.8.1 | BSD-2-Clause | Copyright (c) 2015, Dave Cheney |
| github.com/boombuler/barcode | v1.1.0 | MIT | Copyright (c) 2014 Florian Sundermann |
| github.com/wneessen/go-mail | v0.8.1 | MIT | Copyright (c) 2022-2025 The go-mail Authors |
| github.com/zeebo/xxh3 | v1.0.2 | BSD-2-Clause | Copyright (c) 2012-2014, Yann Collet; Copyright (c) 2019, Jeff Wendling |
| golang.org/x/crypto | v0.58.0 | BSD-3-Clause | Copyright 2009 The Go Authors |
| golang.org/x/oauth2 | v0.37.0 | BSD-3-Clause | Copyright 2009 The Go Authors |
| golang.org/x/sync | v0.24.0 | BSD-3-Clause | Copyright 2009 The Go Authors |
| golang.org/x/sys | v0.49.0 | BSD-3-Clause | Copyright 2009 The Go Authors |
| golang.org/x/text | v0.43.0 | BSD-3-Clause | Copyright 2009 The Go Authors |

Teks lisensi lengkap tiap modul ada di module cache setelah `go mod download` (`$(go env GOMODCACHE)/<modul>@<versi>/LICENSE`).

### NOTICE dari komponen Apache-2.0

Disalin apa adanya sesuai Pasal 4(d) Apache License 2.0.

```text
--- github.com/coreos/go-oidc/v3 ---
CoreOS Project
Copyright 2014 CoreOS, Inc

This product includes software developed at CoreOS, Inc.
(http://www.coreos.com/).

--- github.com/prometheus/client_golang ---
Prometheus instrumentation library for Go applications
Copyright 2012-2015 The Prometheus Authors

This product includes software developed at
SoundCloud Ltd. (http://soundcloud.com/).

The following components are included in this product:

perks - a fork of https://github.com/bmizerany/perks
https://github.com/beorn7/perks
Copyright 2013-2015 Blake Mizerany, Björn Rabenstein
See https://github.com/beorn7/perks/blob/master/README.md for license details.

Go support for Protocol Buffers - Google's data interchange format
http://github.com/golang/protobuf/
Copyright 2010 The Go Authors
See source code for license details.

--- github.com/prometheus/client_model ---
Data model artifacts for Prometheus.
Copyright 2012-2015 The Prometheus Authors

This product includes software developed at
SoundCloud Ltd. (http://soundcloud.com/).

--- github.com/prometheus/common ---
Common libraries shared by Prometheus Go components.
Copyright 2015 The Prometheus Authors

This product includes software developed at
SoundCloud Ltd. (http://soundcloud.com/).
```

## 5. Alat pengembangan dan uji (tidak didistribusikan)

Hanya dipakai saat build atau tes, tidak ikut dalam image produksi maupun bundel peramban.

| Alat | Versi | Lisensi |
|---|---|---|
| vite | 8.3.4 | MIT |
| @vitejs/plugin-react | 6.1.2 | MIT |
| typescript | 6.0.3 | Apache-2.0 |
| @tailwindcss/vite | 4.3.3 | MIT |
| @biomejs/biome | 2.5.15 | MIT OR Apache-2.0 |
| vitest | 5.0.5 | MIT |
| @playwright/test | 1.64.1 | Apache-2.0 |
| msw | 3.0.3 | MIT |
| jsdom | 30.1.3 | MIT |
| @testing-library/react, /dom, /jest-dom | 16.3.3, 10.4.2, 7.0.1 | MIT |
| @types/react, @types/react-dom | 19.3.0 | MIT |
| github.com/testcontainers/testcontainers-go | v0.44.0 | MIT |
| golang.org/x/vuln (govulncheck, dijalankan di CI) | v1.9.0 | BSD-3-Clause |
| gitleaks (dijalankan di CI dan hook pre-push) | action v3.0.0 | MIT |

## 6. Image kontainer (dijalankan tanpa modifikasi)

| Image | Dipakai untuk | Lisensi perangkat lunak utama |
|---|---|---|
| `postgres:18.6-alpine3.24` | `postgres`, `absensi-db`, `db-init`, `absensi-db-init` | PostgreSQL License |
| `rabbitmq:4.3.6-management-alpine` | `rabbitmq` | MPL-2.0 |
| `nginxinc/nginx-unprivileged:1.30.6-alpine3.24` | `gateway`, `web` | BSD-2-Clause (nginx) |
| `gcr.io/distroless/static-debian13:nonroot` | basis image `api`, `worker`, `absensi` | Apache-2.0 (distroless); paket Debian di dalamnya (ca-certificates, tzdata, base-files) mengikuti lisensi masing-masing |
| `golang:1.27.2-alpine3.24` | tahap build Go (tidak ikut image akhir) | BSD-3-Clause (Go) |
| `node:24.22.0-bookworm-slim` | tahap build web (tidak ikut image akhir) | MIT (Node.js) |

Image dipin dengan digest sha256 di `docker-compose.yml` dan Dockerfile masing-masing. Paket Alpine/Debian di dalam image tunduk pada lisensinya sendiri.

## 7. Layanan pihak ketiga (bukan pustaka)

Tripay (payment gateway sandbox), Google Identity (OIDC), server SMTP, dan Cloudflare dipakai sebagai layanan lewat API atau jaringan dan tunduk pada syarat layanan masing-masing. Aspek data pribadinya dijelaskan di [`docs/pdp/PROSESOR.md`](docs/pdp/PROSESOR.md).
