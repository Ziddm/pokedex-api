---
title: "Go Spellbook — pokedex-api"
project: "pokedex-api"
stack: ["Go", "PostgreSQL", "pgx/v5", "Docker", "OpenAPI", "GitHub Actions"]
---

# Go Spellbook — `pokedex-api`

Quick-reference spellbook of Go packages, architecture patterns, concurrency rules, SQL safety, and DevOps practices learned while building `pokedex-api`.

## Table of Contents
1. [Standard Library Packages Used](#standard-library-packages-used)
2. [Packages & Visibility](#packages--visibility)
3. [Architecture, HTTP & Interfaces](#architecture-http--interfaces)
4. [Concurrency & Synchronization](#concurrency--synchronization)
5. [Unit & Integration Testing](#unit--integration-testing)
6. [PostgreSQL & `pgx/v5`](#postgresql--pgxv5)
7. [Production Hardening, Middleware & Security](#production-hardening-middleware--security)
8. [Observability, Migrations, OpenAPI & DevOps](#observability-migrations-openapi--devops)
9. [When to Refactor](#when-to-refactor)
10. [CLI, `curl` & Local DevOps Spells](#cli-curl--local-devops-spells)

---

## Standard Library Packages Used

| Package | What it does | Where we use it |
|---|---|---|
| `cmp` | Generic ordered comparisons (`-1`, `0`, `+1`) for sorting. | `cmp.Compare(a.ID, b.ID)` |
| `context` | Carries request cancellation, timeouts, and deadlines across function/DB calls. | `r.Context()`, `List(ctx context.Context)` |
| `crypto/rand` / `crypto/subtle` | Cryptographic random bytes (`rand.Read`) & constant-time secret compare (`ConstantTimeCompare`). | `X-Request-ID`, `requireAPIKey` |
| `encoding/hex` | Encodes raw random bytes into readable hex strings. | `hex.EncodeToString(b[:])` |
| `encoding/json` | Converts between Go values and JSON streams. | `json.NewEncoder(w).Encode`, `json.NewDecoder(r.Body).Decode` |
| `errors` | Creates sentinel errors (`errors.New`) and unwraps error chains (`errors.Is`, `errors.As`). | `errNotFound`, `errors.Is`, `errors.As` |
| `fmt` | Formatted printing & writing to `io.Writer`. | `fmt.Fprintf(w, ...)` in `/metrics` |
| `log/slog` | Structured JSON/text logger built into Go stdlib. | `slog.New(slog.NewJSONHandler(os.Stdout, nil))` |
| `net` / `net/http` | IP parsing (`net.SplitHostPort`), HTTP server, router (`ServeMux`), status codes, & `MaxBytesReader`. | `http.Server`, `http.NewServeMux()`, `http.StatusOK` |
| `net/http/httptest` | In-memory fake HTTP requests and response recorders for unit tests (no port needed). | `httptest.NewRequest`, `httptest.NewRecorder` |
| `os` / `os/signal` / `syscall` | Reads env vars (`os.Getenv`) and catches OS signals (`Ctrl+C` / `SIGTERM`). | `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` |
| `slices` | Generic slice helpers (`SortFunc`, `Contains`). | `slices.SortFunc`, `slices.Contains` |
| `strconv` | String-to-number conversions (`Atoi`). | `strconv.Atoi(limitStr)` |
| `strings` | String utilities & readers (`ToLower`, `TrimSpace`, `NewReader`). | Case-insensitive lookup, `POST` test bodies |
| `sync` / `sync/atomic` | Concurrency primitives (`RWMutex`, `Mutex`, `WaitGroup`) & lock-free counters (`atomic.Int64`). | `pokemonStore`, `rateLimitMiddleware`, `appMetrics` |
| `testing` | Go's built-in unit testing framework. | `*testing.T`, `t.Run`, `t.Fatalf`, `t.Errorf`, `t.Skip`, `t.Cleanup` |
| `time` | Durations, timestamps, and elapsed time measurement. | Server timeouts, `time.Since(start)`, rate-limit windows |

---

## Packages & Visibility

### `package main` vs Library Packages
- **`package main`** compiles into a **runnable executable** (must define `func main()`).
- Every other package name (`http`, `store`, etc.) is a **library package** meant to be imported.
- All `.go` files in the same folder share the same package name (`main.go` + `main_test.go` both use `package main`).
- Folders named `internal/` are special: only code inside your own module can import them.

### Exported vs Unexported Names
Go controls visibility with the first letter—no `public` or `private` keywords.
```go
type Pokemon struct{}      // Capitalized -> exported (public across packages)
type pokemonStore struct{} // lowercase   -> unexported (private to this package)
```

---

## Architecture, HTTP & Interfaces

### Dependency Injection with Struct Methods & Interfaces
Attach handlers to a `server` struct holding a **`PokemonStore` interface** (implicit interface: any struct implementing those 5 methods satisfies it automatically).
```go
type PokemonStore interface {
	Get(ctx context.Context, name string) (Pokemon, error)
}
var _ PokemonStore = (*pokemonStore)(nil) // compile-time check: guarantees *pokemonStore satisfies PokemonStore
```
- **Sentinel errors + `errors.Is`:** define shared errors (`errNotFound = errors.New(...)`) and check with `errors.Is(err, errNotFound)` (works even when errors are wrapped with `fmt.Errorf("%w", err)`).
- **HTTP Status Families:**
  - `2xx` = success (`200` OK, `201` Created, `204` No Content)
  - `4xx` = client fault (`400` Bad Request, `401` Unauthorized, `404` Not Found, `409` Conflict, `429` Too Many Requests)
  - `5xx` = server fault (`500` Internal Server Error)

### Extracting `routes() http.Handler` (Restaurant Analogy)
- **Request (`*http.Request`)** = customer order slip
- **ResponseWriter** = empty serving tray
- **Middleware** = front-door reception (panic recovery, request-ID, logging, CORS, rate limit, body limit)
- **ServeMux (router)** = head waiter routing each request to the right handler
- **Handler** = specialist chef turning 1 Request into 1 Response

Returning `http.Handler` from `(s *server) routes()` lets unit tests call `srv.routes().ServeHTTP(rec, req)` directly in memory without opening `:8080`.

### Writing a JSON Response (`writeJSON`)
Order matters—headers must be set **before** `WriteHeader`.
```go
w.Header().Set("Content-Type", "application/json")
w.WriteHeader(status)
_ = json.NewEncoder(w).Encode(data)
```

### Empty JSON Array `[]` vs `null`, Sorting & Deleting
```go
var bad []Pokemon                        // JSON -> null
good := make([]Pokemon, 0, len(items))   // JSON -> [] (pre-allocated capacity)

slices.SortFunc(list, func(a, b Pokemon) int {
	return cmp.Compare(a.ID, b.ID)
})

delete(s.items, key)                     // remove map entry
w.WriteHeader(http.StatusNoContent)      // 204 No Content (no body)
```

### Go Bracket & Syntax Cheat Sheet (`()`, `{}`, `[]`)
- **`()`** — function params (`name Type`, or `_ context.Context` to ignore), receivers, and function calls (`writeJSON(w, 200, p)`).
- **`{}`** — code blocks (`if`, `for`, `func`) and struct/map/slice literals (`Pokemon{ID: 1}`). *(Rule: `} else {` must stay on the same line—and early `return` usually removes `else`!)*
- **`[]`** — slices/arrays, indexing, and map key types (`[]string`, `items[name]`, `map[string]Pokemon`).
- **Zero values & multi-var:** `var created, conflicts int` declares both as `int` initialized to `0`.

---

## Concurrency & Synchronization

### `sync.RWMutex` (Read vs Write Locks)
**Mutex** = *Mutual Exclusion* (only 1 writer at a time). Allows many concurrent readers (`RLock`/`RUnlock`) OR one exclusive writer (`Lock`/`Unlock` — no `WLock()`, so it matches `sync.Locker`).
- **Glued `defer` rule:** in fast store methods (no slow HTTP I/O), put `defer s.mu.Unlock()` on the **exact next line** after `s.mu.Lock()` — never call `Unlock()` a second time (double-unlock panics!).
- **Manual unlock rule:** unlock **manually** *before* slow work like `slices.SortFunc`, JSON encoding, or `next.ServeHTTP` so other requests aren't blocked waiting!

### Goroutines, `sync.WaitGroup`, `defer`, & Buffered Channels
```go
var wg sync.WaitGroup
results := make(chan int, workers) // buffered channel (thread-safe queue)

for range workers {
	wg.Add(1) // MUST be called BEFORE `go func()`, never inside it!
	go func() {
		defer wg.Done() // `defer` delays execution until the function exits (even on panic)
		results <- 201
	}()
}

wg.Wait()      // block until counter reaches 0
close(results) // seal channel so `for code := range results` knows when to stop
```

---

## Unit & Integration Testing

### `httptest` (In-Memory `curl`)
```go
srv := &server{store: newPokemonStore()}
req := httptest.NewRequest(http.MethodGet, "/health", nil)
rec := httptest.NewRecorder()
srv.routes().ServeHTTP(rec, req)
```
- **Gotcha:** `json.NewEncoder.Encode` adds a trailing `\n`, so use `strings.TrimSpace(rec.Body.String())` when comparing raw response strings like `"[]"`.
- **`t.Fatalf` vs `t.Errorf`:** `t.Fatalf` stops the test immediately (use before indexing or after decode error); `t.Errorf` marks failed and keeps running (great inside loops).
- **`fmt` verbs:** `%d` (int), `%s` (raw string), `%q` (quoted string — exposes empty strings/spaces!), `%v` (any type/error).
- **Table-driven tests:** put cases in `tests := []struct{ ... }{ ... }` and run `for _, tc := range tests { t.Run(tc.name, ...) }`.
- **Integration tests:** `t.Skip("DATABASE_URL not set")` skips DB tests offline; `t.Cleanup(func() { ... })` always deletes test rows when finished.

---

## PostgreSQL & `pgx/v5`

### `pgxpool.Pool` — 3 Query Methods (Kitchen Analogy)
`*pgxpool.Pool` is a concurrency-safe connection pool (no Go mutex needed; Postgres handles concurrency).
- **`s.pool.Query(ctx, sql, ...)`** — fetch **many** rows (`List`); always `defer rows.Close()` and check `rows.Err()`.
- **`s.pool.QueryRow(ctx, sql, ...).Scan(...)`** — fetch **1** row (`Get`, `UPDATE ... RETURNING`); returns `pgx.ErrNoRows` if missing.
- **`s.pool.Exec(ctx, sql, ...)`** — run write without returning rows (`INSERT`, `DELETE`); check `tag.RowsAffected() == 0` for `404`.

### SQL Safety & Postgres Error Codes
- **Parameterized queries (`$1`, `$2`, ...):** never build SQL with `fmt.Sprintf` — `$1` placeholders prevent **SQL injection**.
- **`nil` slice -> `[]string{}`:** `pgx` sends a `nil` slice as SQL `NULL`, which fails `NOT NULL` columns (`types TEXT[] NOT NULL`).
- **`errors.As(err, &pgErr)` + SQLSTATE `"23505"`:** `"23505"` is PostgreSQL's standard `unique_violation` code; check `pgErr.ConstraintName` (`pokemon_pkey` vs `pokemon_name_key`) to distinguish duplicate ID vs duplicate Name.

---

## Production Hardening, Middleware & Security

### `http.Server` Timeouts & Graceful Shutdown
Never use bare `http.ListenAndServe` in production (it has zero timeouts). Configure `&http.Server{ReadTimeout, WriteTimeout, IdleTimeout}`, run `ListenAndServe` in a goroutine (ignoring `http.ErrServerClosed`), wait on `<-ctx.Done()`, and call `httpSrv.Shutdown(shutdownCtx)` with a 10s deadline so in-flight requests finish cleanly.
- **`.env` security rule:** commit `.env.example` (placeholders), **git-ignore `.env`** so secrets never hit GitHub.

### HTTP Middleware & Security Hardening
Every Go middleware has the signature `func(next http.Handler) http.Handler`:
- **Panic Recovery:** `recover()` **only** catches panics inside `defer func() { ... }()`.
- **Struct Embedding (`statusRecorder`):** embed `http.ResponseWriter` and override `WriteHeader(code)` to capture status codes for access logs.
- **Body Limit:** `r.Body = http.MaxBytesReader(w, r.Body, 1<<20)` blocks giant-body DoS attacks.
- **CORS Preflight:** answer `http.MethodOptions` with `204 No Content` + `Access-Control-Allow-*` headers.
- **Rate Limiting:** unlock `mu.Unlock()` **manually before `next.ServeHTTP`** (never `defer` across slow downstream handlers!).
- **Constant-Time Secret Compare (Anti Timing Attack):** always compare API keys/tokens with `subtle.ConstantTimeCompare([]byte(got), []byte(s.apiKey)) != 1` (not `==`, which exits early on the first wrong byte and leaks key characters via timing!).
- **Query Params & Variable Shadowing:** use `r.URL.Query()` + `strconv.Atoi`; assign to a temp `value` inside `if` (`limit = value`) so `:=` doesn't shadow an outer variable—and never name a variable `string`!

---

## Observability, Migrations, OpenAPI & DevOps

- **Lock-free metrics (`sync/atomic`):** `atomic.Int64` (`.Add(1)` / `.Load()`) is faster than a mutex for counters and 100% race-free; serve `/metrics` in Prometheus text format (`text/plain; version=0.0.4`).
- **Versioned SQL migrations (`migrations/`):**
  - Never edit old migration files once live—add numbered `00002_*.up.sql` (`ALTER TABLE ...`) + `.down.sql` (rollback) pairs.
  - Prevents wiping production data when adding new columns, enables instant rollback, and keeps PC, laptop, and cloud DBs identical.
  - **SQL gotcha:** unlike Go, SQL forbids a trailing comma on the last column inside `CREATE TABLE (...);`.
- **OpenAPI 3.0 (`openapi.yaml`):** machine-readable "restaurant menu" documenting all endpoints, query/path params, schemas, and `X-API-Key` auth (YAML rules: 2 spaces, never Tabs, quote status codes like `"200"`).
- **Multi-stage `Dockerfile` + Compose:** Stage 1 (`golang:alpine`) caches `go.mod`/`go.sum` and compiles a static Linux binary (`CGO_ENABLED=0`); Stage 2 (`alpine:3.21`) copies only the binary and runs as non-root `appuser` (~36.7 MB). Inside Docker Compose, the DB host is the service name (`postgres`), not `localhost`, and `depends_on: condition: service_healthy` waits for `pg_isready`.
- **CI (`.github/workflows/ci.yml`):** runs `go vet ./...` and `go test -race -count=1 -v ./...` automatically on every push/PR (same YAML syntax works on GitHub Actions, local `act`, and Forgejo Actions!).

---

## When to Refactor
No magic line-count rule—refactor when you hit one of these 4 signals:
1. **Hard to test** (global state or routes trapped in `main()`).
2. **Too much scrolling between unrelated code** (~300–500 lines).
3. **Swapping implementations** (e.g. adding PostgreSQL behind a `Store` interface).
4. **Rule of Three** (extract a helper on the 3rd copy-paste).

---

## CLI, `curl` & Local DevOps Spells

### Go & Docker (MSYS2 UCRT64)
```bash
gofmt -w .                               # auto-format all Go files
go vet ./...                             # static analysis for common Go bugs
go test -v ./...                         # run unit tests verbosely
CGO_ENABLED=1 go test -race -count=1 ./... # uncached unit + concurrency race tests
docker compose up -d --build             # build & start API + PostgreSQL stack
docker compose down                      # stop containers (keeps DB volume)
```

### `curl` Spells (Terminal HTTP Client)
```bash
curl -i http://localhost:8080/api/v1/pokemon                    # GET (default method)
curl -i -X POST http://localhost:8080/api/v1/pokemon \
  -H "Content-Type: application/json" \
  -d '{"id":25,"name":"Pikachu","base_xp":112,"types":["electric"]}'
```
- `-i` — include HTTP status line & headers in output
- `-X <METHOD>` — set HTTP method (`POST`, `PUT`, `DELETE`)
- `-H "<Key>: <Val>"` — send an HTTP header (e.g. `X-API-Key`)
- `-d '<body>'` — send request body (`r.Body`)
- `\` — split a long bash command across multiple lines

### Dual Git Remotes (GitHub + Local Forgejo) & `~/.bashrc`
```bash
git remote add forgejo http://localhost:3000/<user>/pokedex-api.git
git push origin main     # GitHub (triggers GitHub Actions CI)
git push forgejo main    # Local Forgejo (~100 MB Go Git server)
```
*(In MSYS2 Mintty, paste with `Shift+Insert` or Right-click -> Paste; reload aliases with `source ~/.bashrc`.)*
