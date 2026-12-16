# Zidd: [FILE: Dockerfile] Multi-stage Docker build (analogi: Pabrik -> Kotak Pengiriman).
# Stage 1 (Pabrik / builder): pakai image `golang:alpine` (~300 MB) untuk compile binary statis Go.
# Stage 2 (Kotak Pengiriman): mulai dari `alpine:3.21` (~5 MB), salin HANYA binary hasil compile (tanpa compiler/source code)
# dan jalankan sebagai user non-root `appuser` agar image akhir cuma ~15 MB dan aman!

# === STAGE 1: BUILDER ===
FROM golang:alpine AS builder
WORKDIR /app
ENV GOTOOLCHAIN=auto

# Zidd: Copy go.mod & go.sum dulu sebelum *.go agar layer `go mod download` di-cache oleh Docker saat kode Go berubah.
COPY go.mod go.sum ./
RUN go mod download

COPY *.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -o /pokedex-api .

# === STAGE 2: RUNTIME ===
FROM alpine:3.21
RUN adduser -D -H appuser
WORKDIR /app

COPY --from=builder /pokedex-api /app/pokedex-api

USER appuser
EXPOSE 8080
ENTRYPOINT ["/app/pokedex-api"]
