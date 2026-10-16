# Sistem Absensi QR (mitra): image terpisah dari backend core.
# Build context: absensi/ (lihat .dockerignore, deny-by-default).
# Target default (stage terakhir) menghasilkan biner /app/absensi.

FROM golang:1.27.2-alpine3.24@sha256:f92b6ef800e499660581efdabdf25d9d817a9d124eaf900924f0504e7e27e12d AS build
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

FROM gcr.io/distroless/static-debian13:nonroot@sha256:e2e927ec666bae08560abb3c55d0659eceabb657f56b6782ab500a9fc7f555e3 AS absensi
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
