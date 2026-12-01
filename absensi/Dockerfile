# Sistem Absensi QR (mitra): image terpisah dari backend core.
# Build context: absensi/ (lihat .dockerignore, deny-by-default).
# Target default (stage terakhir) menghasilkan biner /app/absensi.

FROM golang:1.27.4-alpine3.24@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS build
ENV CGO_ENABLED=0 \
    GOTOOLCHAIN=local \
    GOFLAGS=-mod=readonly
WORKDIR /src
# Tanpa "go mod download" terpisah: go.mod juga memuat dependensi khusus tes
# integrasi (testcontainers) yang tidak perlu diunduh untuk biner. go build
# hanya mengunduh modul yang dipakai ./cmd/absensi (cache mount tetap dipakai).
COPY . .
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags='-s -w' -o /out/absensi ./cmd/absensi

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS absensi
LABEL org.opencontainers.image.vendor=eventbemhim \
      org.opencontainers.image.title="eventbemhim-absensi" \
      org.opencontainers.image.description="Sistem Absensi QR (mitra), terpisah dari core"
COPY --from=build /out/absensi /app/absensi
ENV HTTP_ADDR=:8080 \
    TZ=UTC
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=30s --retries=3 \
    CMD ["/app/absensi", "healthcheck"]
ENTRYPOINT ["/app/absensi"]
CMD ["serve"]
