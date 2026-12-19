# AGENTS.md

Standalone Go module and CLI (`cmd/blobl`) for Bloblang, extracted from Benthos `v4.86.0`.

## Rules

- **No new dependencies** unless explicitly requested. Allowed: `klauspost/compress`, `xeipuuv/gojsonschema`. Use stdlib or `internal/`.
- **Preserve upstream Benthos `v4.86.0` behavior**, including edge cases. Only divergences listed in `README.md` are allowed.
- **Update `README.md`** when CLI flags, public APIs, or upstream divergences change.

## Verify

```bash
gofmt -l .        # must print nothing
go vet ./...
go mod verify
go build ./... && go build ./cmd/blobl
go test -race -shuffle=on ./...
```

If dependencies change: `go mod tidy && git diff --exit-code go.mod go.sum`.

## Layout

- Root package: public API and `builtin_*.go` (built-ins registered in `init()`).
- `schema/`: common schema types (see `schema/decimal_types.md`).
- `cmd/blobl/`: CLI and `blobl server` playground.
- `internal/bloblang/{parser,query,mapping,field}`: parser, runtime, executor, interpolation.
- `internal/gabs`, `internal/timefmt`, `internal/period`, `internal/bloblang/query/id.go`: pure-Go replacements for upstream deps — edge-case sensitive.
- `internal/testutil/{assert,require}`: lightweight stdlib test assertion helpers.

## Tests

- Don't mutate `GlobalEnvironment()` in tests; use `NewEnvironment()` / `NewEmptyEnvironment()`.
- Every `.Example(...)` is executed by `builtin_examples_test.go`. Use `.ExampleNotTested(...)` only for non-deterministic output.
- Compatibility fixes need a case in `TestUpstreamCompatRegressions` (`builtin_compat_test.go`).

## Built-ins

- Put language primitives needing `query.FunctionContext` in `internal/bloblang/query/`; everything else in a root `builtin_*.go`.
- Register with `MustRegister{Function,Method}V2` (or `MustRegisterAdvanced*`) in `init()`.
- Names must be lowercase snake_case.
- Mark host-state access (env, fs, hostname, network) `.Impure()`. Clock functions are intentionally not impure.
- Use `.Static()` only for deterministic plugins.
- Never return `value.Delete` / `value.Nothing` from plugins.
- Executors are reused concurrently; stateful built-ins (e.g. `counter`) must be race-free.
- Dynamic `.bloblang()` must stay `OnlyPure().NoMessage()` with imports disabled.

## Compatibility Invariants

- `gabs`: `MergeFn` is a no-op for non-map sources; `*` wildcard matches arrays only and returns `nil` when nothing matches; `Flatten`/`collapse` don't escape `.` or `~`; `collapse(include_empty: true)` on `{}` yields `{"": struct{}{}}`; deleting an index from a root array doesn't mutate it.
- `timefmt`: `strptime` defaults the year to 1900, applies `%p` with `%H`, parses `%Z%z` non-greedily, and rejects invalid dates; `strftime` falls back to a numeric offset for `%Z`, supports `%v`, and caps width at 1024; `time.LoadLocation` runs only for names containing `/`, and results are cached.
- `period`: signed components (`P-1D`, `PT-30M`).
- `id.go`: `uuid_v7()` stays monotonic within a millisecond and clamps pre-1970 times; `nanoid(0)` returns `""`; `nanoid(0, alphabet)` errors.

## `blobl server` Security

Keep these in place: `Host` check (`isAllowedHost`), `Origin` check (`isAllowedOrigin`), `Content-Type: application/json` on `POST /execute`, the 10 MiB body cap, and `ReadHeaderTimeout`.
