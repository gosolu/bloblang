# bloblang

Standalone Go module and CLI extracted from [Redpanda Benthos](https://github.com/redpanda-data/benthos) (`v4.86.0`, commit `4e48e9de9b0ad5859ffca16fca7f7e37257e5127`).

## Install

Library:

```bash
go get github.com/gosolu/bloblang
```

CLI (`blobl`):

```bash
go install github.com/gosolu/bloblang/cmd/blobl@latest
```

## Library Usage

Importing `github.com/gosolu/bloblang` automatically registers all built-in pure and IO Bloblang functions and methods (encoding/compression including `zstd`, strings, numbers, objects, time, schema inference, `env`, `file`, `file_rel`, `hostname`, etc.).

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

### Sandboxed / Isolated Environments

To restrict IO or impure functions (such as `env`, `file`, `hostname`):

```go
env := bloblang.NewEnvironment().OnlyPure()
exe, err := env.Parse(`root.name = this.name.uppercase()`)
```

Or start from an empty environment and register only custom plugins:

```go
env := bloblang.NewEmptyEnvironment()
```

## CLI Usage (`blobl`)

Transform newline-delimited JSON from stdin:

```bash
echo '{"foo":"bar"}' | blobl 'root.foo = this.foo.uppercase()'
```

Use a mapping file and input file:

```bash
blobl -i input.jsonl -f ./mapping.blobl --pretty
```

Launch the local interactive Bloblang editor web app:

```bash
blobl server
```

## Package Layout

- `github.com/gosolu/bloblang` — public Bloblang API and auto-registered built-in pure & IO functions/methods
- `github.com/gosolu/bloblang/schema` — common schema types used by `infer_schema()`
- `github.com/gosolu/bloblang/cmd/blobl` — standalone `blobl` CLI and local web playground
- `internal/...` — parser, query engine, mapping executor, compression codecs, and supporting utilities

## License

MIT License — see [LICENSE](./LICENSE). Original implementation Copyright Redpanda Data, Inc.
