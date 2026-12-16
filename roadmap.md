# `pokedex-api` Roadmap

**Overall Progress:** 100% COMPLETE! (All 7 Phases built by hand!)

---

## Phase 1: Core API & Concurrency-Safe Store (100%)
- [x] `Pokemon` model with JSON tags (`id`, `name`, `base_xp`, `types`)
- [x] `GET /health` -> `200 OK` `{"status":"ok"}`
- [x] `GET /api/v1/pokemon` -> `200 OK` sorted ascending by ID (`[]` when empty, never `null`)
- [x] `GET /api/v1/pokemon/{name}` -> case-insensitive lookup (`200 OK` / `404 Not Found`)
- [x] `POST /api/v1/pokemon` -> JSON validation (`400`), lowercase normalization, atomic duplicate name check (`409` / `201`)
- [x] `sync.RWMutex` concurrency safety verified under `CGO_ENABLED=1 go run -race .`

## Phase 2: Testable Architecture & Unit Tests (100%)
- [x] Refactor global `store` into `server` struct + `newPokemonStore()` + `(s *server) routes() http.Handler`
- [x] `TestHealth` (`200`)
- [x] `TestListPokemon` (sorted order + empty `[]`)
- [x] `TestGetPokemon` (table-driven: `200` lowercase, `200` mixed-case, `404`)
- [x] `TestCreatePokemon` (table-driven: `201`, `400` bad JSON / missing name / invalid ID, `409` duplicate)
- [x] `TestConcurrentCreateAndList` (`sync.WaitGroup` + goroutines verified with `go test -race`)

## Phase 3: Full CRUD & Validation (100%)
- [x] Unique `ID` conflict check on `POST /api/v1/pokemon` (`409 Conflict`)
- [x] `PUT` / `PATCH /api/v1/pokemon/{name}` (update existing Pokémon)
- [x] `DELETE /api/v1/pokemon/{name}` (`204 No Content` / `404 Not Found`)
- [x] Unit tests covering update, delete, and duplicate ID conflict

## Phase 4: Storage Interface & PostgreSQL (100%)
- [x] Define a `PokemonStore` interface to decouple HTTP handlers from storage internals
- [x] Split codebase cleanly (`main.go`, `handlers.go`, `store.go`, `store_memory.go`, `store_postgres.go`)
- [x] PostgreSQL schema + parameterized queries with `pgx/v5` and `context.Context`
- [x] Integration tests against PostgreSQL (`TestPostgresStoreCRUD`)

## Phase 5: Production Polish (100%)
- [x] Configuration via environment variables (`PORT`, `DATABASE_URL`)
- [x] Structured logging with standard library `log/slog`
- [x] Custom `http.Server` with `ReadTimeout` / `WriteTimeout` / `IdleTimeout`
- [x] Graceful shutdown with `signal.NotifyContext` + `srv.Shutdown(ctx)`

## Phase 6: API Hardening, Auth & Middleware (100%)
- [x] HTTP middleware chain: request-ID, access logging, and panic recovery
- [x] Request body size limit (`http.MaxBytesReader`), CORS, and basic rate limiting
- [x] Pagination & filtering on `GET /api/v1/pokemon` (`?limit=20&offset=0`, `?type=fire`)
- [x] Auth middleware (API key via `X-API-Key` + `subtle.ConstantTimeCompare`) protecting write endpoints (`POST`, `PUT`, `DELETE`)

## Phase 7: Migrations, Observability, Docs & DevOps (100%)
- [x] Versioned database migrations (`migrations/00001_init_pokemon.up.sql` & `.down.sql`)
- [x] Observability: `GET /metrics` (Prometheus counters via `sync/atomic`)
- [x] API contract documentation (`openapi.yaml` — OpenAPI 3.0 spec)
- [x] Multi-stage `Dockerfile` + `docker-compose.yml` (API + PostgreSQL with healthcheck)
- [x] GitHub Actions CI (`.github/workflows/ci.yml`) running `go test -race ./...` and `go vet ./...` on every push
