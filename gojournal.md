# Go Spellbook — `pokedex-api`

Quick-reference spellbook of Go packages, patterns, and gotchas learned while building `pokedex-api`.

---

## Standard Library Packages Used

| Package | What it does | Where we use it |
|---|---|---|
| `cmp` | Generic ordered comparisons (`-1`, `0`, `+1`) for sorting. | `cmp.Compare(a.ID, b.ID)` |
| `context` | Carries request cancellation, timeouts, and deadlines across function/DB calls. | `r.Context()`, `List(ctx context.Context)` |
| `crypto/rand` / `crypto/subtle` | Cryptographic random bytes (`rand.Read`) & constant-time secret comparison (`ConstantTimeCompare`). | `X-Request-ID`, `requireAPIKey` |
| `encoding/json` | Converts between Go values and JSON streams. | `json.NewEncoder(w).Encode(...)`, `json.NewDecoder(r.Body).Decode(...)` |
| `errors` | Creates sentinel errors (`errors.New`) and unwraps error chains (`errors.Is`, `errors.As`). | `errNotFound`, `errors.Is(err, errNotFound)` |
| `log/slog` | Structured JSON/text logger built into Go stdlib. | `slog.New(slog.NewJSONHandler(os.Stdout, nil))` |
| `os` / `os/signal` | Reads env vars (`os.Getenv`) and catches OS signals (`Ctrl+C` / `SIGTERM`). | `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` |
| `net/http` | Built-in HTTP server, router (`ServeMux`), request/response types, and status codes. | `http.NewServeMux()`, `http.ListenAndServe`, `http.StatusOK` |
| `net/http/httptest` | In-memory fake HTTP requests and response recorders for unit tests (no port needed). | `httptest.NewRequest(...)`, `httptest.NewRecorder()` |
| `slices` | Generic helpers for working with slices (sorting, searching, cloning). | `slices.SortFunc(list, ...)` |
| `strings` | String manipulation and readers. | `strings.ToLower`, `strings.TrimSpace`, `strings.NewReader` |
| `sync` / `sync/atomic` | Concurrency primitives (`sync.RWMutex`, `sync.WaitGroup`) and lock-free counters (`atomic.Int64`). | `pokemonStore`, `appMetrics` |
| `testing` | Go's built-in unit testing framework. | `*testing.T`, `t.Run`, `t.Fatalf`, `t.Errorf` |

---

## Packages & Visibility

### `package main` vs Library Packages
`package main` compiles into a **runnable executable** (must define `func main()`). Every other package name (e.g. `http`, `store`) is a **library package** meant to be imported.
- All `.go` files in the same folder must share the same package name (`main.go` + `main_test.go` both use `package main`).
- Folders named `internal/` are special: only code inside your own module can import them.

### Exported vs Unexported Names
Go controls visibility with the first letter—no `public` or `private` keywords.
```go
type Pokemon struct{}      // Capitalized -> exported (public across packages)
type pokemonStore struct{} // lowercase   -> unexported (private to this package)
```

---

## Architecture & HTTP

### Dependency Injection with Struct Methods & Interfaces
Attach handlers to a `server` struct holding a **`PokemonStore` interface** (implicit interface = any type with those 5 methods satisfies it automatically).
```go
type PokemonStore interface {
	Get(ctx context.Context, name string) (Pokemon, error)
}
var _ PokemonStore = (*pokemonStore)(nil) // compile-time check: guarantees *pokemonStore satisfies PokemonStore
```
- **Sentinel errors + `errors.Is`:** define shared errors (`errNotFound = errors.New(...)`) and check with `errors.Is(err, errNotFound)` (works even when wrapped with `fmt.Errorf("%w", err)`).
- **HTTP Status Families:** `2xx` = success (`200` OK, `201` Created, `204` No Content), `4xx` = client fault (`400` Bad Request, `404` Not Found, `409` Conflict), `5xx` = server fault (`500` Internal Server Error).

### Extracting `routes() http.Handler`
`http.ServeMux` implements `http.Handler` (`ServeHTTP(w, r)`). Returning it from `routes()` lets tests hit your real routes and `r.PathValue("name")` without starting `ListenAndServe`.
```go
func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/pokemon/{name}", s.handleGetPokemon)
	return mux
}
```

### Writing a JSON Response (`writeJSON`)
Order matters—headers must be set **before** `WriteHeader`.
```go
w.Header().Set("Content-Type", "application/json")
w.WriteHeader(status)
_ = json.NewEncoder(w).Encode(data)
```

### Empty JSON Array `[]` vs `null`
A `nil` slice encodes to `null`; an initialized length-0 slice encodes to `[]`.
```go
var bad []Pokemon                        // JSON -> null
good := make([]Pokemon, 0, len(items))   // JSON -> [] (and pre-allocates capacity)
```

### Sorting Slices
```go
slices.SortFunc(list, func(a, b Pokemon) int {
	return cmp.Compare(a.ID, b.ID)
})
```

---

## Concurrency

### `sync.RWMutex` (Read vs Write Locks)
**Mutex** = *Mutual Exclusion* (only 1 writer at a time). Allows many concurrent readers (`RLock`/`RUnlock`) OR one exclusive writer (`Lock`/`Unlock` — no `WLock()`, so it matches `sync.Locker`).
- **Glued `defer` rule:** in pure store methods (no slow HTTP I/O), put `defer s.mu.Unlock()` on the **exact next line** after `s.mu.Lock()` — and never call `Unlock()` a second time (double-unlock panics!).
- **Exception (`List`):** manual `s.mu.RUnlock()` right before `slices.SortFunc` keeps sorting outside the lock.
```go
// Read path: copy data, then unlock BEFORE sorting or encoding JSON
s.store.mu.RLock()
p, ok := s.store.items[name]
s.store.mu.RUnlock()

// Write path: keep duplicate check + insert atomic under the SAME Lock
s.store.mu.Lock()
if _, exists := s.store.items[key]; exists {
	s.store.mu.Unlock() // must unlock on EVERY return path!
	return
}
s.store.items[key] = created
s.store.mu.Unlock()
```

### Goroutines, `sync.WaitGroup`, `defer`, & Buffered Channels
Used to spawn concurrent workers, wait until all finish, and collect results safely.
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

### Zero Values & Multi-Variable Declaration
Every Go type starts with a safe zero value (`0`, `""`, `false`), so `var created, conflicts int` initializes both to `0` immediately.

### Deleting from Maps & `204 No Content`
Use Go's built-in `delete(m, key)` to remove a map entry; REST `DELETE` returns `204 No Content` with no response body.
```go
delete(s.store.items, name)
w.WriteHeader(http.StatusNoContent)
```

### Go Bracket Cheat Sheet (`()`, `{}`, `[]`)
- **`()`** — function params (`name Type`, e.g. `pokemon Pokemon`, or `_ context.Context` to ignore), receivers, and function calls (`writeJSON(w, 200, p)`)
- **`{}`** — code blocks (`if`, `for`, `func`) and struct/map/slice literals (`Pokemon{ID: 1}`). *(Rule: `} else {` must stay on the same line, never on a new line—and early `return` usually removes the need for `else`!)*
- **`[]`** — slices/arrays, indexing, and map key types (`[]string`, `items[name]`, `map[string]Pokemon`)

---

## Unit Testing

### `httptest` (In-Memory `curl`)
```go
srv := &server{store: newPokemonStore()}
req := httptest.NewRequest(http.MethodGet, "/health", nil)
rec := httptest.NewRecorder()
srv.routes().ServeHTTP(rec, req)
```
- **Gotcha:** `json.NewEncoder.Encode` adds a trailing `\n`, so use `strings.TrimSpace(rec.Body.String())` when comparing raw response strings like `"[]"`.

### `t.Fatalf` vs `t.Errorf`
- `t.Fatalf(...)` — fails and **stops** the test immediately (use when continuing would panic or make no sense, e.g. wrong status code, broken JSON decode, wrong slice length).
- `t.Errorf(...)` — fails and **keeps running** (great inside loops so you see all mismatches at once).

### `fmt` Format Verbs in Tests & Logs
- `%d` — integer (`200`, `100`)
- `%s` — raw string (`pikachu`)
- `%q` — quoted string (`"pikachu"`, `""` — makes empty strings/spaces obvious!)
- `%v` — default value for any type (`err`, structs, slices)

### Table-Driven Tests + `t.Run`
Put scenarios in a slice of anonymous structs and loop over them as isolated subtests.
```go
tests := []struct {
	name       string
	path       string
	wantStatus int
}{
	{name: "found", path: "/api/v1/pokemon/bulbasaur", wantStatus: http.StatusOK},
	{name: "missing", path: "/api/v1/pokemon/mewtwo", wantStatus: http.StatusNotFound},
}

for _, tc := range tests {
	t.Run(tc.name, func(t *testing.T) { /* fresh srv + request + assertions */ })
}
```

### Integration Tests (`t.Skip` & `t.Cleanup`)
- `t.Skip("DATABASE_URL not set")` skips DB tests gracefully when Docker isn't running, so `go test ./...` always works offline.
- `t.Cleanup(func() { ... })` automatically deletes test rows when the test finishes (even if it fails!).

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

### `http.Server` Timeouts & Graceful Shutdown
Never use bare `http.ListenAndServe` in production (it has zero timeouts). Configure `&http.Server{ReadTimeout, WriteTimeout, IdleTimeout}`, run `ListenAndServe` in a goroutine (ignoring `http.ErrServerClosed`), wait on `<-ctx.Done()`, and call `httpSrv.Shutdown(shutdownCtx)` with a 10s deadline so in-flight requests finish cleanly.
- **`.env` security rule:** Commit `.env.example` (placeholders), **git-ignore `.env`** so secrets never hit GitHub.

### HTTP Middleware & Security Hardening
Every Go middleware has the signature `func(next http.Handler) http.Handler` (restaurant reception checkpoints before the router/handlers):
- **Panic Recovery:** `recover()` **only** catches panics inside `defer func() { ... }()`.
- **Struct Embedding (`statusRecorder`):** embed `http.ResponseWriter` and override `WriteHeader(code)` to capture status codes for access logs.
- **Body Limit:** `r.Body = http.MaxBytesReader(w, r.Body, 1<<20)` blocks giant-body DoS attacks.
- **CORS Preflight:** answer `http.MethodOptions` with `204 No Content` + `Access-Control-Allow-*` headers.
- **Rate Limiting:** unlock `mu.Unlock()` **manually before `next.ServeHTTP`** (never `defer` across slow downstream handlers!).
- **Constant-Time Secret Compare (Anti Timing Attack):** always compare API keys/tokens with `subtle.ConstantTimeCompare([]byte(got), []byte(s.apiKey)) != 1` (not `==`, which exits early on the first wrong byte and leaks key characters via timing!).
- **Query Params & Variable Shadowing:** use `r.URL.Query()` + `strconv.Atoi`; assign to a temp `value` inside `if` (`limit = value`) so `:=` doesn't shadow an outer variable—and never name a variable `string`!

### Observability, Migrations, OpenAPI & DevOps (Phase 7)
- **Lock-free metrics (`sync/atomic`):** `atomic.Int64` (`.Add(1)` / `.Load()`) is faster than a mutex for counters and 100% race-free; serve `/metrics` in Prometheus text format (`text/plain; version=0.0.4`).
- **Versioned SQL migrations (`migrations/`):**
  - Never edit old migration files once live—add numbered `00002_*.up.sql` (`ALTER TABLE ...`) + `.down.sql` (rollback) pairs.
  - Prevents wiping production data when adding new columns, enables instant rollback, and keeps PC, laptop, and cloud DBs identical.
  - **SQL gotcha:** unlike Go, SQL forbids a trailing comma on the last column inside `CREATE TABLE (...);`.
- **OpenAPI 3.0 (`openapi.yaml`):** machine-readable "restaurant menu" documenting all endpoints, query/path params, schemas, and `X-API-Key` auth (YAML rules: 2 spaces, never Tabs, quote status codes like `"200"`).
- **Multi-stage `Dockerfile` + Compose:** Stage 1 (`golang:alpine`) caches `go.mod`/`go.sum` and compiles a static Linux binary (`CGO_ENABLED=0`); Stage 2 (`alpine:3.21`) copies only the binary and runs as non-root `appuser` (~15 MB). Inside Docker Compose, the DB host is the service name (`postgres`), not `localhost`, and `depends_on: condition: service_healthy` waits for `pg_isready`.
- **CI (`.github/workflows/ci.yml`):** runs `go vet ./...` and `go test -race -count=1 -v ./...` automatically on every push/PR (same YAML syntax works on GitHub Actions, local `act`, and Forgejo Actions!).

---

## When to Refactor
No magic line-count rule—refactor when you hit one of these 4 signals:
1. **Hard to test** (global state or routes trapped in `main()`).
2. **Too much scrolling between unrelated code** (~300–500 lines).
3. **Swapping implementations** (e.g. adding PostgreSQL behind a `Store` interface).
4. **Rule of Three** (extract a helper on the 3rd copy-paste).

---

## CLI Spells (MSYS2 UCRT64)
```bash
gofmt -w .                            # auto-format all Go files
go build .                            # compile check
go test -v ./...                      # run all unit tests verbosely
CGO_ENABLED=1 go test -race -v ./...  # run unit tests with race detector
CGO_ENABLED=1 go run -race .          # run HTTP server with race detector
```

### `curl` Spells (Terminal HTTP Client)
`curl` sends raw HTTP requests from the terminal—like a browser without a UI.
```bash
curl -i http://localhost:8080/api/v1/pokemon                    # GET (default method)
curl -i -X POST http://localhost:8080/api/v1/pokemon \
  -H "Content-Type: application/json" \
  -d '{"id":25,"name":"Pikachu","base_xp":112,"types":["electric"]}'
```
- `-i` — include HTTP status line & headers in output
- `-X <METHOD>` — set HTTP method (`POST`, `PUT`, `DELETE`)
- `-H "<Key>: <Val>"` — send an HTTP header
- `-d '<body>'` — send request body (`r.Body`)
- `\` — split a long bash command across multiple lines
