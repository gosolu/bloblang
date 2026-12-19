# bloblang

A standalone Go library and CLI (`blobl`) for [Bloblang](https://docs.redpanda.com/redpanda-connect/guides/bloblang/about/) — a fast, expressive mapping language for transforming, filtering, and validating structured data.

## Installation

### Go Library

Requires Go 1.25+.

```bash
go get github.com/gosolu/bloblang
```

### CLI (`blobl`)

Install via `go install`:

```bash
go install github.com/gosolu/bloblang/cmd/blobl@latest
```

Or download a prebuilt static binary for Linux, macOS, or Windows (`amd64`/`arm64`) from the [GitHub Releases](https://github.com/gosolu/bloblang/releases) page.

---

## CLI Usage (`blobl`)

`blobl` reads newline-delimited documents from stdin (or a file), applies a Bloblang mapping to each document, and prints the result to stdout.

### Quick Examples

Transform JSON from stdin:

```bash
echo '{"name":"world","items":[1,2,3]}' | blobl '
  root.greeting = "hello " + this.name.uppercase()
  root.count = this.items.length()
'
```

Output:

```json
{"count":3,"greeting":"hello WORLD"}
```

Run a mapping file against a JSONL file and pretty-print the output:

```bash
blobl -i input.jsonl -f ./mapping.blobl --pretty
```

Process raw text lines (instead of parsing each line as JSON) with `-r` / `--raw`:

```bash
printf 'alice\nbob\n' | blobl -r 'root.user = content().string().uppercase()'
```

Load environment variables from `.env` files (supports glob patterns and repeatable `-e` flags) and use `${VAR}` / `${VAR:default}` interpolation or `env("VAR")` inside mappings:

```bash
blobl -e .env -i events.jsonl '
  root.env = env("APP_ENV").or("dev")
  root.data = this
'
```

Speed up large streams with multiple worker threads (note: output ordering is not preserved when `-t > 1`):

```bash
blobl -t 4 -i large.jsonl -f ./transform.blobl > out.jsonl
```

### CLI Flags

```text
Usage:
  blobl [flags] [mapping]
  blobl server [flags]

Flags:
  -t, --threads int          Number of processing threads; when >1 ordering is not guaranteed (default 1)
  -r, --raw                  Consume raw strings instead of parsing input as JSON
  -p, --pretty               Pretty-print JSON output
  -f, --file string          Execute a mapping from a file (cannot be combined with an inline mapping)
  -i, --input string         Read input from a file instead of stdin
      --max-token-length int Maximum line buffer size in bytes (default 65536)
  -e, --env-file string      Load environment variables from a dotenv file (repeatable, supports globs)
  -h, --help                 Show help
```

### Interactive Web Playground (`blobl server`)

Launch a local web editor to write and test mappings interactively:

```bash
blobl server
```

Load existing mapping/input files and auto-save edits back to disk (`-w` / `--write`):

```bash
blobl server -m ./mapping.blobl -i ./sample.json --write
```

Server flags:

```text
      --host string          Host to bind to (default "localhost")
  -p, --port string          Port to bind to (default "4195")
  -n, --no-open              Do not open the browser automatically
  -m, --mapping-file string  Initial mapping file to load
  -i, --input-file string    Initial input file to load
  -w, --write                Write edits back to the mapping and/or input files
```

> **Security note:** `blobl server` is intended for local development and debugging only. Because mappings can call `env()`, `file()`, and `hostname()`, do not expose it to untrusted networks.

---

## Go Library Usage

Importing `github.com/gosolu/bloblang` automatically registers all built-in pure and IO Bloblang functions and methods.

### Parse and Query

Parse a mapping once and reuse the `*bloblang.Executor` safely across goroutines:

```go
package main

import (
	"fmt"
	"log"

	"github.com/gosolu/bloblang"
)

func main() {
	exe, err := bloblang.Parse(`
root.greeting = "hello " + this.name.uppercase()
root.count = this.items.length()
`)
	if err != nil {
		log.Fatal(err)
	}

	res, err := exe.Query(map[string]any{
		"name":  "world",
		"items": []any{1, 2, 3},
	})
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("%#v\n", res)
}
```

Inputs and outputs follow standard Go `encoding/json` shapes (`map[string]any`, `[]any`, `string`, `float64`/`int64`, `bool`, `nil`, `[]byte`).

### Filtering Documents (`ErrRootDeleted`)

When a mapping assigns `root = deleted()`, `Query` and `Overlay` return `bloblang.ErrRootDeleted` so callers can drop/filter messages cleanly:

```go
exe, err := bloblang.Parse(`
root = if this.ignore == true { deleted() } else { this }
`)
if err != nil {
	log.Fatal(err)
}

res, err := exe.Query(map[string]any{"ignore": true})
if errors.Is(err, bloblang.ErrRootDeleted) {
	// Document filtered out; skip it.
}
```

### Overlaying onto an Existing Structure

Use `Executor.Overlay` to apply mapping assignments directly onto an existing Go value instead of building a brand-new root:

```go
exe, err := bloblang.Parse(`root.updated = true`)
if err != nil {
	log.Fatal(err)
}

var target any = map[string]any{"existing": "keep"}
if err := exe.Overlay(map[string]any{}, &target); err != nil {
	log.Fatal(err)
}
// target is now map[string]any{"existing": "keep", "updated": true}
```

### Structured Parse Errors

Syntax errors return `*bloblang.ParseError` with line/column info and a formatted multiline snippet:

```go
exe, err := bloblang.Parse(`root.a = this.b.unknown_method()`)
if err != nil {
	var pErr *bloblang.ParseError
	if errors.As(err, &pErr) {
		fmt.Printf("line %d, col %d:\n%s\n", pErr.Line, pErr.Column, pErr.ErrorMultiline())
	}
}
```

### Sandboxed & Isolated Environments

Use an isolated `*bloblang.Environment` when executing untrusted or user-provided mappings:

```go
// Remove impure functions/methods (env, file, file_rel, hostname),
// disable file imports, and cap recursive map calls.
env := bloblang.NewEnvironment().
	OnlyPure().
	WithDisabledImports().
	WithMaxMapRecursion(32)

exe, err := env.Parse(`root.name = this.name.uppercase()`)
```

Other useful environment controls:

- `bloblang.NewEmptyEnvironment()` — start with zero built-ins and register only what you allow.
- `env.WithoutFunctions("env", "file")` / `env.WithoutMethods("bloblang")` — block specific features.
- `env.WithCustomImporter(fn)` — resolve `import` statements from an in-memory map or custom store instead of disk.
- `env.Deactivated()` — parse and validate mappings without instantiating/running constructors.
- `env.WalkFunctions(...)` / `env.WalkMethods(...)` — inspect all available functions and methods (useful for docs or autocomplete).

### Registering Custom Functions and Methods

Register plugins on an isolated `env` (recommended) or globally via `bloblang.RegisterFunctionV2` / `bloblang.RegisterMethodV2`. Names must be lowercase `snake_case`.

```go
env := bloblang.NewEnvironment()

// Custom function with named/positional parameters
spec := bloblang.NewPluginSpec().
	Description("Adds a greeting prefix to a name.").
	Param(bloblang.NewStringParam("name")).
	Param(bloblang.NewStringParam("prefix").Default("Hello"))

err := env.RegisterFunctionV2("greet", spec, func(args *bloblang.ParsedParams) (bloblang.Function, error) {
	name, err := args.GetString("name")
	if err != nil {
		return nil, err
	}
	prefix, err := args.GetString("prefix")
	if err != nil {
		return nil, err
	}
	return func() (any, error) {
		return prefix + ", " + name, nil
	}, nil
})

// Custom method using typed adapter (StringMethod, Int64Method, ArrayMethod, ObjectMethod, etc.)
err = env.RegisterMethodV2("exclaim", bloblang.NewPluginSpec(), func(_ *bloblang.ParsedParams) (bloblang.Method, error) {
	return bloblang.StringMethod(func(s string) (any, error) {
		return s + "!", nil
	}), nil
})

exe, err := env.Parse(`root.msg = greet(name: this.user).exclaim()`)
// {"user":"Ada"} -> {"msg":"Hello, Ada!"}
```

---

## Bloblang Language Quick Reference

| Concept | Example |
|---|---|
| Copy input to output | `root = this` |
| Map fields | `root.id = this.user.id` |
| Local variables | `let full = this.first + " " + this.last` |
| Delete a field or drop doc | `root.secret = deleted()` / `root = deleted()` |
| Fallback on null / error | `root.role = this.role.or("guest")` / `this.n.number().catch(0)` |
| Conditionals | `root.tier = if this.score >= 90 { "gold" } else { "standard" }` |
| Pattern matching | `root.label = match this.code { 200 => "ok", _ => "err" }` |
| Array transform & filter | `root.tags = this.tags.filter(t -> t != "").map_each(t -> t.lowercase())` |
| Reusable named maps | `map clean { root = this.trim().lowercase() }` then `this.email.apply("clean")` |

### Built-in Capabilities

- **Objects & Arrays:** `map_each`, `map_each_key`, `filter`, `fold`, `flatten`, `collapse`, `merge`, `assign`, `squash`, `with`, `without`, `keys`, `values`, `key_values`, `sort`, `sort_by`, `unique`, `zip`, `concat`, `slice`, `exists`, `contains`, `sum`, `length`.
- **Strings & Parsing:** `uppercase`, `lowercase`, `capitalize`, `trim`, `split`, `join`, `replace`, `re_replace`, `format`, `parse_json`, `format_json`, `parse_csv`, `parse_logfmt`, `parse_url`, `parse_form_url_encoded`, HTML/URL escaping.
- **Numbers & Math:** `int64`, `uint64`, `float64`, `float32`, `abs`, `ceil`, `floor`, `round`, `pow`, `sin`, `cos`, `tan`, `log`, `log10`, `pi()`, `range()`, `random_int()`, `counter()`.
- **Timestamps & Durations:** `now()`, `timestamp_unix*()`, `ts_parse`, `ts_strptime`, `ts_format`, `ts_strftime`, `ts_tz`, `ts_round`, `ts_sub`, `ts_add_iso8601`, `ts_sub_iso8601`, `parse_duration`, `parse_duration_iso8601`.
- **Encoding, Crypto & Compression:** `encode`/`decode` (base64, hex, etc.), `hash`, `encrypt_aes`/`decrypt_aes`, `uuid_v4()`, `uuid_v5`, `uuid_v7()`, `ksuid()`, `nanoid()`, `compress`/`decompress` (`gzip`, `pgzip`, `zlib`, `flate`, `snappy`, `zstd`; plus `bzip2` decompression).
- **Schemas & Validation:** `json_schema` (JSON Schema validation), `infer_schema` (common schema inference via `github.com/gosolu/bloblang/schema`).
- **Environment & IO (impure):** `env`, `file`, `file_rel`, `hostname`.

---

## Performance

The parser and execution engine are heavily optimized for low latency and minimal heap allocations while preserving full upstream Bloblang syntax and semantics:

- **Parsing:** ~27×–50× faster with ~98% fewer allocations (e.g., complex mappings parse in ~26 µs vs ~815 µs).
- **Execution:** ~1.2×–5.5× faster across field traversal, assignments, arithmetic, collection pipelines (`map_each`, `filter`, `all`, `sort_by`), object merges, and timestamp formatting, with 60%–99% fewer allocations on hot paths.

See [PERFORMANCE.md](./PERFORMANCE.md) for full benchmark results and implementation details.

---

## Notes

Compared to the [Redpanda Bloblang reference](https://docs.redpanda.com/redpanda-connect/guides/bloblang/about/):

- `parse_yaml`, `format_yaml`, and the `lz4` compression algorithm are not included.
- `pgzip` runs single-threaded (standard gzip, wire-compatible).
- `ts_strptime` rejects invalid calendar dates (e.g., Feb 30 or day 366 in a non-leap year) instead of rolling them over.
- `capitalize` keeps digit-prefixed words unchanged (`1st` → `1st`) and splits words on underscores (`hello_world` → `Hello_World`).

## License

MIT — see [LICENSE](./LICENSE).
