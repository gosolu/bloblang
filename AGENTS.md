# AGENTS.md

Technical guide for AI coding agents working on `github.com/gosolu/bloblang`.

## Project Overview

Standalone Go module (`go 1.25.0`) and CLI (`cmd/blobl`) extracted from Redpanda Benthos `v4.86.0` (commit `4e48e9de9b0ad5859ffca16fca7f7e37257e5127`).

### Core Principles

1. **Minimal third-party dependencies.** Only keep `github.com/klauspost/compress`, `github.com/xeipuuv/gojsonschema`, and `github.com/stretchr/testify` (tests). Do **not** add new external dependencies unless explicitly requested; implement helpers in Go stdlib or under `internal/`.
2. **Upstream Benthos `v4.86.0` compatibility.** Preserve upstream Bloblang syntax, runtime semantics, and edge cases. Only intentional divergences documented in `README.md` are permitted (no `parse_yaml`/`format_yaml`/`lz4`, `pgzip` backed by stdlib `compress/gzip`, strict calendar validation in `ts_strptime`, pure-Go `capitalize`, hardened `blobl server`).
3. **CI parity.** Every change must pass the exact checks in `.github/workflows/ci.yml`.

## Verification Commands

Run these before finishing any change:

```bash
gofmt -l .                                # Must print nothing
go vet ./...
go mod verify
go build ./...
go build ./cmd/blobl
go test -race -shuffle=on ./...
```

Targeted test run:

```bash
go test -v -race -run TestName ./path/to/pkg
```

If dependencies change, also verify `go mod tidy && git diff --exit-code go.mod go.sum`.

## Repository Architecture

### Public Packages

- **Root (`package bloblang`, `github.com/gosolu/bloblang`)**
  - Public API:
    - `environment.go`: `Environment`, `GlobalEnvironment()`, `NewEnvironment()`, `NewEmptyEnvironment()`, `Parse()`, `CheckInterpolatedString()`, `Register{Function,Method}{,V2}` / `RegisterAdvanced*`, `OnlyPure()`, `Without*`, `WithDisabledImports()`, `WithCustomImporter()`, `WithMaxMapRecursion()`, `Deactivated()`, `Walk{Functions,Methods}`.
    - `executor.go`: `Executor`, `Query(any)`, `Overlay(any, *any)`, `ErrRootDeleted`.
    - `spec.go`: `PluginSpec`, `ParamDefinition`, `ParsedParams` (V2 typed & named params).
    - `function.go`, `method.go`: plugin signatures (`Function`, `Method`, `Advanced*`) and typed method adapters (`StringMethod`, `BytesMethod`, `TimestampMethod`, `ArrayMethod`, `BoolMethod`, `Int64Method`, `Float64Method`, `ObjectMethod`).
    - `arguments.go`: legacy `ArgSpec` / `ArgError`.
    - `context.go`: `ExecContext`, `ExecFunction`, `ExecResultNothing`, `ExecResultDelete`.
    - `parse_error.go`: `*ParseError` (`Line`, `Column`, `ErrorMultiline()`).
    - `view.go`: `FunctionView`, `MethodView`, `Template*Data` introspection helpers.
    - `util.go`: `ValueToString`, `ValueAs*`, `ValueSanitized`.
    - `executor_unwrapper.go`, `environment_unwrapper.go`: `XUnwrapper()` / `XWrapEnvironment()` internal escape hatches (preserve compatibility; do not promote as public API).
  - Auto-registered built-ins (registered in `func init()` via `MustRegister*`):
    - `builtin_encoding.go`: `compress`, `decompress`.
    - `builtin_general.go`: `counter`.
    - `builtin_io.go`: `hostname`, `env`, `file`, `file_rel` (all marked `.Impure()`).
    - `builtin_numbers.go`: `int64`, `uint64`, `float64`, `float32`, `abs`, `pow`, `sin`, `cos`, `tan`, `pi`, etc.
    - `builtin_objects.go`: `squash`, `with`, `concat`, `zip`.
    - `builtin_schema.go`: `infer_schema`.
    - `builtin_string.go`: `parse_form_url_encoded`.
    - `builtin_time.go`: `ts_*`, `parse_duration*`, and deprecated `*_timestamp*` aliases.
- **`schema/` (`github.com/gosolu/bloblang/schema`)**
  - Common schema representation (`Common`, `CommonType`, `LogicalParams`, `Decimal`/`BigDecimal`, `InferFromAny`, `ParseFromAny`, `ToAny`, `Validate`, `SchemaCache`). See `schema/decimal_types.md` for decimal semantics.
- **`cmd/blobl/` (`package main`)**
  - `main.go`: blank-imports `_ "github.com/gosolu/bloblang"` to trigger built-in registration and invokes `newApp`.
  - `cli.go`: stdlib `flag` CLI with `parseInterleavedFlags` (allows flags before or after the mapping positional arg; stops before `server`), line-oriented execution, worker pool (`--threads`), `.env` loading (`--env-file`).
  - `env_vars.go`: `${VAR}` / `${VAR:default}` interpolation in mappings before parsing.
  - `server.go` + `resources/bloblang_editor_page.html` (`//go:embed`): local web playground (`blobl server`) with optional `--write` file sync.

### Internal Packages (`internal/`)

- `internal/bloblang/`: internal `Environment` wrapper; `package.go` `init()` registers the dynamic `.bloblang(...)` method via `internal/bloblang/plugins`.
- `internal/bloblang/parser/`: parser combinators (`combinators.go`), mapping/query/arithmetic/literal/field/dotenv parsers, `Context` (importer + function/method sets), and structured `*parser.Error`.
- `internal/bloblang/query/`: AST & execution runtime (`Function`, `Method`, `FunctionSet`, `MethodSet`, `ParsedParams`, `arithmetic.go`, `iterator.go`, `literals.go`, `encoding.go`, `functions.go`, `methods*.go`, `id.go` for UUID v4/v5/v7, nanoid, and KSUID).
- `internal/bloblang/mapping/`: `Executor` (`Exec`, `ExecOnto`, `MapPart`), statements, assignments, and targets.
- `internal/bloblang/field/`: `${!...}` interpolated field expressions.
- `internal/value/`: canonical Go value types (`string`, `[]byte`, `int64`, `uint64`, `float64`, `bool`, `[]any`, `map[string]any`, `time.Time`), coercion helpers (`IGet*`, `ITo*`, `ISanitize`), and sentinels `value.Delete` / `value.Nothing`.
- **Pure-Go replacements for upstream third-party deps (high sensitivity to edge cases):**
  - `internal/gabs/`: replaces `Jeffail/gabs/v2` (dynamic container lookup/mutation/merge/flatten/JSON encoding).
  - `internal/timefmt/`: replaces `itchyny/timefmt-go` (`strftime` formatting & `strptime` parsing).
  - `internal/period/`: replaces `rickb777/period` (ISO 8601 duration parsing & calendar/duration arithmetic).
  - `internal/bloblang/query/id.go`: replaces `gofrs/uuid`, `matoous/go-nanoid`, etc.
- `internal/compress/`: codec registry (`gzip`, `pgzip`, `zlib`, `flate`, `snappy`, `zstd`; `bzip2` decompress-only).
- `internal/message/`, `internal/filepath/` (`ifs`), `internal/redact/`: internal message batch abstraction, OS/HTTP filesystem & globbing helpers, and redaction helpers.

## Key Invariants & Pitfalls

### Registration, Isolation, and Tests
- **Do not mutate `GlobalEnvironment()` in unit tests** unless testing global registration itself; CI runs `go test -race -shuffle=on ./...`. Use `bloblang.NewEnvironment()` or `bloblang.NewEmptyEnvironment()`.
- **Doc examples are executable tests.** `builtin_examples_test.go` (`TestFunctionExamples`, `TestMethodExamples`) parses and executes every `.Example(...)` attached to every registered function/method in `GlobalEnvironment()`. Use `.ExampleNotTested(...)` only for non-deterministic or machine-dependent examples.
- **Upstream regression tests live in `builtin_compat_test.go`.** Whenever fixing a compatibility bug in `internal/gabs`, `internal/timefmt`, `internal/period`, or `internal/bloblang/query`, add an end-to-end case to `TestUpstreamCompatRegressions`.
- **Naming constraint.** Function, method, and parameter names are validated against `^[a-z0-9]+(_[a-z0-9]+)*$` (lowercase snake_case).

### Pure vs. Impure & Static Evaluation
- Any function or method that reads/mutates host state (env vars, filesystem, hostname, network) **must** call `.Impure()` on its `PluginSpec` so `env.OnlyPure()` and dynamic `.bloblang()` exclude it. Clock functions (`now`, `timestamp_unix*`) are intentionally **not** marked impure.
- `.Static()` / `.StaticWithFunc(...)` enables parse-time constant folding when arguments/targets are literals. Never mark non-deterministic or uncached side-effecting plugins as static.
- Dynamic `.bloblang()` (`internal/bloblang/plugins/bloblang.go`) intentionally runs in `OnlyPure().NoMessage()` with `DisabledImports()` — do not relax this sandbox.

### Runtime Values & Concurrency
- `value.Delete` (`ExecResultDelete`) and `value.Nothing` (`ExecResultNothing`) are internal control sentinels. Custom plugins must **never** return them directly; `Executor.Query` / `Executor.Overlay` translate `value.Delete` into `ErrRootDeleted`.
- Parsed `*Executor` instances are safe for concurrent reuse across goroutines (each `Query`/`Overlay` allocates fresh `Vars`). Stateful built-ins (e.g., `counter`) must synchronize internal state (`sync.Mutex`) and remain race-free under `-race`.

### Compatibility Invariants in Pure-Go Replacements
- **`internal/gabs`**:
  - `MergeFn` must be a no-op when the source value is not a `map[string]any` (affects `merge`, `assign`, `squash`).
  - Wildcard `*` path lookup applies to arrays only (never maps) and returns `nil` (not found) on empty matches.
  - `Flatten` / `collapse` must not JSON-Pointer-escape `.` or `~` in keys, and `collapse(include_empty: true)` on `{}` must yield `{"": struct{}{}}`.
  - Deleting an index on a root array must not mutate the root value.
- **`internal/timefmt`**:
  - `strptime` defaults omitted year to `1900`, applies `%p` with `%H`, handles `%Z%z` without greedy over-consumption, and rejects invalid calendar dates (intentional divergence).
  - `strftime` falls back to numeric offset for `%Z` on unnamed zones, supports `%v`, and caps format width at `1024` to prevent memory exhaustion DoS.
  - Only call `time.LoadLocation` for IANA names containing `/`, and cache loaded locations.
- **`internal/period`**:
  - Support signed individual components (e.g., `P-1D`, `PT-30M`).
- **`internal/bloblang/query/id.go`**:
  - `uuid_v7()` must be monotonic within the same millisecond and clamp pre-1970 timestamps.
  - `nanoid(0)` returns `""`; `nanoid(0, alphabet)` returns an error (`size must be positive integer`).

### `blobl server` Security Invariants (`cmd/blobl/server.go`)
`blobl server` executes user-supplied mappings in `GlobalEnvironment()` (which exposes `env()`, `file()`, `hostname()`) and can write files when `--write` is enabled. Preserve all existing defenses:
- `Host` header validation (`isAllowedHost`) to mitigate DNS rebinding.
- `Origin` validation (`isAllowedOrigin`) and strict `Content-Type: application/json` check on `POST /execute` to mitigate cross-site POSTs.
- Request body cap (`maxExecuteBodyBytes = 10 << 20` via `http.MaxBytesReader`).
- `ReadHeaderTimeout` on `http.Server`.

## Adding or Modifying Built-ins

1. Choose the right layer:
   - Core language/query primitives (requiring direct access to `query.FunctionContext`, message batch, or target AST): `internal/bloblang/query/`.
   - Standard library built-ins: appropriate `builtin_*.go` file in the root package.
2. Define a `PluginSpec` via `NewPluginSpec()` with:
   - `.Category(...)`, `.Description(...)`, `.Param(...)` definitions.
   - `.Impure()` if it touches host state; `.Static()` / `.StaticWithFunc(...)` only if deterministic.
   - `.Example(...)` cases (automatically verified by `builtin_examples_test.go`).
3. Register via `MustRegisterFunctionV2` / `MustRegisterMethodV2` (or `MustRegisterAdvanced*` if `ExecContext` or `NewQueryParam` is required) inside `func init()`.
4. Add unit tests in `builtin_*_test.go` (and `builtin_compat_test.go` if covering Benthos edge cases).
5. Update `README.md` if CLI flags, public APIs, or upstream differences change.

## CI & Releases

- **CI (`.github/workflows/ci.yml`)**: runs on push/PR to `main` (`ubuntu-latest`): `go mod verify`, `go mod tidy` clean check, `gofmt -l .`, `go vet ./...`, `go build ./...`, `go build ./cmd/blobl`, and `go test -race -shuffle=on -coverprofile=coverage.out -covermode=atomic ./...`.
- **Release (`.github/workflows/release.yml`)**: triggered on `v*` tags; re-runs verify/vet/test, cross-compiles static (`CGO_ENABLED=0`) `blobl` binaries for `linux`/`darwin`/`windows` (`amd64`/`arm64`) packaged with `LICENSE` and `README.md`, generates `checksums.txt`, and publishes a GitHub Release.
