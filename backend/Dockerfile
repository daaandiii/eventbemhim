# syntax=docker/dockerfile:1
# Backend Eventbemhim: satu build, dua target runtime ("api" dan "worker").
# Build context: direktori backend/.
#   docker build --target api    -t eventbemhim-api    backend
#   docker build --target worker -t eventbemhim-worker backend
# Tidak ada ENTRYPOINT: compose memakai command exec form lengkap, misalnya
# ["/app/api","migrate","up"] dan ["/app/worker","rabbit-init"].
# Tidak ada HEALTHCHECK di image (image yang sama dipakai one-shot migrate/rabbitmq-init);
# compose mendefinisikan healthcheck: ["CMD","/app/api","healthcheck"] / ["CMD","/app/worker","healthcheck"].

FROM golang:1.27.4-alpine3.24@sha256:70bd7ddea8b6cbe5d6943cde279d6b67feb10cc924fb9100d1d8757c1575b280 AS deps
WORKDIR /src
ENV CGO_ENABLED=0 \
    GOFLAGS=-mod=readonly \
    GOTOOLCHAIN=local
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod download

FROM deps AS build
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags='-s -w' -o /out/api ./cmd/api && \
    go build -trimpath -ldflags='-s -w' -o /out/worker ./cmd/worker && \
    go build -trimpath -ldflags='-s -w' -o /out/seed ./cmd/seed && \
    go build -trimpath -ldflags='-s -w' -o /out/tripaysim ./cmd/tripaysim

FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS worker
LABEL org.opencontainers.image.vendor=eventbemhim \
      org.opencontainers.image.title="eventbemhim-worker" \
      org.opencontainers.image.source="https://github.com/daaandiii/eventbemhim"
COPY --from=build --chown=nonroot:nonroot /out/worker /app/worker
USER nonroot:nonroot
EXPOSE 8081
CMD ["/app/worker"]

# Target "api" diletakkan terakhir supaya build tanpa --target menghasilkan api.
FROM gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5 AS api
LABEL org.opencontainers.image.vendor=eventbemhim \
      org.opencontainers.image.title="eventbemhim-api" \
      org.opencontainers.image.source="https://github.com/daaandiii/eventbemhim"
COPY --from=build --chown=nonroot:nonroot /out/api /app/api
# Alat profil "tools" compose (seed data demo, simulator callback Tripay).
COPY --from=build --chown=nonroot:nonroot /out/seed /app/seed
COPY --from=build --chown=nonroot:nonroot /out/tripaysim /app/tripaysim
USER nonroot:nonroot
EXPOSE 8080
CMD ["/app/api"]
