# `pokedex-api`

Idiomatic Go REST API for a Pokédex — built with the Go standard library (`net/http`, `log/slog`, `sync`, `sync/atomic`, `httptest`), PostgreSQL (`pgx/v5`), OpenAPI 3.0, multi-stage Docker, and GitHub Actions CI.

## System Architecture

![Pokédex API System Architecture](docs/architecture.svg)

## Quick Start

### Option 1: Full Docker Stack (API + PostgreSQL)
```bash
docker compose up -d --build
```
Stop containers (keeps PostgreSQL data in `postgres_data` volume):
```bash
docker compose down
```

### Option 2: Local Go (In-Memory or PostgreSQL)
```bash
# In-memory store (no database needed)
go run .

# PostgreSQL store (copy .env.example -> .env first, with Docker Postgres running)
set -a && source .env && set +a
go run .
```

## Running Tests
```bash
# Unit + race detector tests (in-memory)
CGO_ENABLED=1 go test -race -count=1 -v ./...

# Include live PostgreSQL integration test
DATABASE_URL="postgres://pokedex:pokedex@localhost:5432/pokedex?sslmode=disable" \
  CGO_ENABLED=1 go test -race -count=1 -v ./...

# Static analysis
go vet ./...
```

## Manual Smoke Tests (`curl` + Docker)

```bash
# 1. Check containers & image size
docker compose ps
docker images pokedex-api-api

# 2. Health, List, Filter, Pagination
curl -i http://localhost:8080/health
curl -i http://localhost:8080/api/v1/pokemon
curl -i "http://localhost:8080/api/v1/pokemon?type=fire"
curl -i "http://localhost:8080/api/v1/pokemon?limit=2&offset=1"

# 3. Full CRUD (POST -> PUT -> DELETE)
# (If API_KEY is set, add: -H "X-API-Key: <your-key>")
curl -i -X POST http://localhost:8080/api/v1/pokemon \
  -H "Content-Type: application/json" \
  -d '{"id":25,"name":"Pikachu","base_xp":112,"types":["electric"]}'

curl -i -X PUT http://localhost:8080/api/v1/pokemon/pikachu \
  -H "Content-Type: application/json" \
  -d '{"base_xp":150,"types":["electric","steel"]}'

curl -i -X DELETE http://localhost:8080/api/v1/pokemon/pikachu

# 4. Prometheus metrics & structured JSON access logs
curl http://localhost:8080/metrics
docker logs --tail 15 pokedex-api
```

## Project Docs
- [openapi.yaml](openapi.yaml) — OpenAPI 3.0 API contract
- [roadmap.md](roadmap.md) — 7-phase completion checklist
- [gojournal.md](gojournal.md) — Go learning spellbook

## MSYS2 Shell Shortcuts (`~/.bashrc`)
Optional one-word aliases for MSYS2 UCRT64 (paste with `Shift+Insert` or right-click -> Paste):
```bash
cat << 'EOF' >> ~/.bashrc

# Pokedex API shortcuts
alias poke-up='cd ~/Projects/pokedex-api && docker compose up -d'
alias poke-build='cd ~/Projects/pokedex-api && docker compose up -d --build'
alias poke-down='cd ~/Projects/pokedex-api && docker compose down'
alias poke-test='cd ~/Projects/pokedex-api && CGO_ENABLED=1 go test -race -count=1 -v ./...'
EOF

source ~/.bashrc
```

### Dual Push (Forgejo + GitHub)
Push to local Forgejo first with `&&` so if Forgejo fails, GitHub isn't pushed either (keeps both remotes in sync):
```bash
git push forgejo main && git push origin main
```
