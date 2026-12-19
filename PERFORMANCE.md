# Performance

This document details the performance benchmarks and optimizations made to the Bloblang parser, execution engine, `internal/gabs`, and `internal/timefmt`. All optimizations preserve upstream Benthos `v4.86.0` syntax, semantics, and error behavior.

## Benchmark Summary

Measured on `linux/amd64`, AMD EPYC 9554P (`GOMAXPROCS=2`), Go 1.27.4. Each number is the median of `-count=3` runs before and after the optimizations described below.

| Benchmark | Before (ns/op) | After (ns/op) | Speedup | Before (B/op) | After (B/op) | Before (allocs) | After (allocs) |
|---|---:|---:|---:|---:|---:|---:|---:|
| `BenchmarkMappingParser` | 170,043 | 6,331 | **26.9×** | 355,062 | 5,520 | 10,287 | 151 (-98.5%) |
| `BenchmarkParse/Simple` | 155,877 | 3,957 | **39.4×** | 354,580 | 5,072 | 10,283 | 148 (-98.6%) |
| `BenchmarkParse/Complex` | 815,278 | 26,059 | **31.3×** | 1,896,600 | 34,576 | 55,047 | 1,004 (-98.2%) |
| `BenchmarkParse/SingleExpr` | 76,410 | 1,528 | **50.0×** | 179,696 | 2,672 | 5,246 | 93 (-98.2%) |
| `BenchmarkQuerySimpleFields` | 363.0 | 228.3 | **1.59×** | 600 | 352 | 16 | 3 (-81.3%) |
| `BenchmarkQueryNestedAssign` | 812.2 | 635.0 | **1.28×** | 2,536 | 2,032 | 33 | 13 (-60.6%) |
| `BenchmarkQueryArithmeticAndControlFlow` | 716.3 | 501.4 | **1.43×** | 960 | 720 | 24 | 9 (-62.5%) |
| `BenchmarkQueryArrayOps/MapEachNums` | 8,380 | 3,458 | **2.42×** | 10,504 | 3,984 | 212 | 7 (-96.7%) |
| `BenchmarkQueryArrayOps/FilterNums` | 7,651 | 2,641 | **2.90×** | 10,400 | 3,088 | 311 | 7 (-97.7%) |
| `BenchmarkQueryArrayOps/FoldNums` | 21,187 | 13,180 | **1.61×** | 44,288 | 34,568 | 685 | 280 (-59.1%) |
| `BenchmarkQueryArrayOps/AllNums` | 7,274 | 2,165 | **3.36×** | 7,664 | 352 | 307 | 3 (-99.0%) |
| `BenchmarkQueryArrayOps/SortByObjs` | 110,977 | 20,156 | **5.51×** | 154,272 | 42,160 | 4,583 | 212 (-95.4%) |
| `BenchmarkQueryArrayOps/FilterMapObjs` | 13,218 | 4,575 | **2.89×** | 16,920 | 4,008 | 563 | 9 (-98.4%) |
| `BenchmarkQueryObjectOps/Merge` | 4,585 | 2,592 | **1.77×** | 9,576 | 5,920 | 68 | 49 (-27.9%) |
| `BenchmarkQueryObjectOps/Assign` | 4,208 | 2,041 | **2.06×** | 8,456 | 4,800 | 28 | 9 (-67.9%) |
| `BenchmarkQueryObjectOps/Collapse` | 8,738 | 7,891 | **1.11×** | 16,040 | 15,040 | 120 | 113 (-5.8%) |
| `BenchmarkQueryObjectOps/MapEachObj` | 5,364 | 4,219 | **1.27×** | 11,720 | 10,016 | 173 | 109 (-37.0%) |
| `BenchmarkQueryObjectOps/FilterObj` | 4,390 | 3,618 | **1.21×** | 10,664 | 8,960 | 133 | 69 (-48.1%) |
| `BenchmarkQueryStringsAndTime/StringOps` | 744.7 | 621.1 | **1.20×** | 1,096 | 848 | 31 | 18 (-41.9%) |
| `BenchmarkQueryStringsAndTime/Strftime` | 526.2 | 331.9 | **1.59×** | 576 | 440 | 13 | 6 (-53.8%) |
| `BenchmarkQueryStringsAndTime/Strptime` | 288.7 | 244.9 | **1.18×** | 504 | 384 | 10 | 5 (-50.0%) |
| `BenchmarkQueryMapApply` | 25,444 | 18,766 | **1.36×** | 49,112 | 37,792 | 862 | 357 (-58.6%) |

---

## Optimization Details

### 1. Parser (`internal/bloblang/parser/`)

Baseline profiling showed `BenchmarkParse/Complex` doing ~55,000 allocations (1.9 MB) for an 18-line mapping. The root causes and fixes:

- **Eliminate redundant full re-parse (`mapping_parser.go`):** `ParseMapping` previously ran `singleRootMapping` even after `parseExecutor` succeeded with zero remaining input, then discarded `singleRootMapping` in `bestMatch`. It now returns immediately when `parseExecutor` consumes the entire input.
- **Stop rebuilding recursive combinator trees (`query_parser.go`, `query_expression_parser.go`, `query_literal_parser.go`, `query_function_parser.go`, `root_expression_parser.go`, `combinators.go`):**
  - Recursive parsers (`if`, `match`, `brackets`, `dynamicArray`, `dynamicObject`, `functionArgs`, `rootLevelIf`, `LiteralValue`) previously reconstructed large combinator graphs inside their per-call closures on every speculative parse attempt.
  - `queryParser` now creates a single recursive parser per `Context` via a trampoline closure, shares it across all statements in `parseExecutor`, and constructs rarely used sub-parsers (`match`, `if`, `[]`, `{}`, `()`, `import`, `map`, `let`, `meta`) lazily on first encounter.
  - `parseWithTailsWithQuery` reuses pre-built tail parsers across chained `.` accesses instead of allocating new `OneOf`/`Sequence` closures per segment.
- **Leading-token dispatch & speculative error avoidance (`query_parser.go`, `mapping_parser.go`, `query_arithmetic_parser.go`, `combinators.go`):**
  - `queryParser` dispatches directly on the first rune (`$`, `@`, `(`, `[`, `{`, `"`, digits/`-`, identifier/keyword) instead of trying all 9 `OneOf` branches and 7 `literalValueParser` branches and merging discarded `*Error` structs.
  - `mappingStatementWithQuery` only invokes `import`, `map`, `let`, `meta`, and root `if` parsers when the input starts with the corresponding keyword prefix.
  - `Sequence` evaluates `parsers[0]` before allocating the results slice.
  - Static expected-token lists are pre-allocated as full-capped slices (`[:n:n]`) so `Error.Add` never mutates shared backing arrays while avoiding per-failure variadic slice allocations.
- **Tight rune loops for primitive tokens (`combinators.go`, `query_arithmetic_parser.go`, `mapping_parser.go`, `query_function_parser.go`):**
  - `InSet`/`NotInSet` use a `[128]bool` ASCII table instead of `map[rune]struct{}` when all runes are ASCII.
  - `SpacesAndTabs`, `Newline`, `Comment`, `NewlineAllowComment`, `DiscardedWhitespaceNewlineComments`, `SnakeCase`, identifiers, `Number`, `Boolean`, `Null`, `pathParser`, `plainMappingStatementParser`, and `arithmeticOpParser`/`arithmeticParser` use direct rune loops instead of nested `JoinStringPayloads(UntilFail(OneOf(InRange(...))))` combinators.
  - `QuotedString` takes a fast slice-to-string path when no backslashes or control characters (`< 0x20`) are present, avoiding a temporary quoted copy for `strconv.Unquote`.

### 2. Path Traversal, Mutation & Merging (`internal/gabs/`, `internal/bloblang/mapping/`, `internal/bloblang/query/`)

- **Zero-allocation raw traversal & mutation (`internal/gabs/gabs.go`):**
  - Added `SearchRaw`, `SetRaw`, and `DeleteRaw` to avoid allocating `*gabs.Container` wrappers on every field read and assignment.
  - Replaced per-level `updateParent` heap closures in `Set`/`Delete` with stack-local parent tracking (`parentMap`/`parentSlice` tags).
  - Added single-segment `map[string]any` fast paths in `fieldFunction.Exec`, `getMethod.Exec`, `JSONAssignment.Apply`, `SetRaw`, and `DeleteRaw`.
- **Single-clone object merging & pre-sized flattening (`internal/gabs/gabs.go`, `methods_structured.go`):**
  - `merge` and `assign` previously cloned the right-hand object with `value.IClone` and then cloned it a second time inside `gabs.Merge`/`MergeFn` while growing an empty destination map. `gabs.MergeObjects` pre-sizes the output map and clones each side once.
  - `Container.flatten` pre-sizes the output map from the top-level container length.

### 3. Execution Context & Collection Operations (`executor.go`, `internal/bloblang/mapping/`, `internal/bloblang/query/`)

- **Inline `FunctionContext` storage (`query/package.go`, `query/expression.go`):**
  - Replaced heap-escaping `*any` pointers (`value`, `nextValue`) with inline `any` + `bool` fields and added `ValueRaw()`/`PopValueRaw()`, eliminating per-element pointer allocations in `WithValue`.
  - Stored the first named lambda context (`x -> ...`) inline on `FunctionContext` (falling back to a linked list overflow only for nested lambdas), eliminating per-element `&namedContextValue` heap allocations.
  - Mutated `ctx` in place inside `NamedContextFunction.Exec` to avoid redundant struct copies.
- **Loop-hoisted collection iteration (`methods_structured.go`):**
  - Added `iterExec` for `map_each`, `filter`, `all`, `any`, `find_by`, `find_all_by`, `fold`, `map_each_key`, and `sort_by`. It prepares the iteration `FunctionContext` once per loop and unwraps `*NamedContextFunction` lambdas outside the loop so each iteration only updates the bound element value.
- **Precomputed keys in `sort_by` (`methods_structured.go`):**
  - Changed `sort_by` from re-evaluating the key query twice per comparison ($O(N \log N)$ evaluations) to precomputing keys once per element ($O(N)$ evaluations, Schwartzian transform), with typed fast paths when all keys are numeric or all keys are strings.
- **Dynamic-aware `merge` and `assign` (`method_set.go`, `methods_structured.go`):**
  - Registered dynamic-aware constructors for `merge` and `assign` so dynamic `with` arguments (e.g. `this.a.merge(this.b)`) evaluate directly without calling `ParsedParams.ResolveDynamic` and reconstructing closures on every call.
- **Lazy variable map & pre-boxed empty batch (`executor.go`, `mapping/executor.go`, `query/methods.go`):**
  - `mapping.Executor` detects at construction time whether any statement contains a `VarAssignment` (`HasVars()`). When false, `Executor.Query`, `Executor.Overlay`, `mapping.Executor.mapPart`, and `apply` reuse a read-only empty map sentinel instead of allocating a fresh `map[string]any{}` per execution (preserving exact `"variable '...' undefined"` error behavior).
  - `bloblang.Executor` stores `emptyQueryMessage` already boxed as `query.MessageBatch` rather than re-boxing the slice on every `Query`/`Overlay` call.

### 4. Arithmetic & Time Formatting (`internal/bloblang/query/arithmetic.go`, `internal/timefmt/timefmt.go`)

- **Typed fast paths in arithmetic & comparisons (`arithmetic.go`):**
  - `compareOp` previously called `value.RestrictForComparison(left)` before dispatching to `numOpFn`, which boxed every `int64` as a heap-allocated `float64` and immediately discarded it. Added direct fast paths for common `(int64, int64)`, `(float64, float64)`, mixed `int64`/`float64`, `(uint64, uint64)`, `(string, string)`, and `(bool, bool)` pairs across `compareOp`, `sumOp`, and `prodOp`.
  - Replaced a per-call `map[ArithmeticOperator]struct{}` check in `compareOp` with a `switch`.
- **Allocation-free `strftime`/`strptime` helpers (`internal/timefmt/timefmt.go`):**
  - Replaced `strconv.Itoa`, `fmt.Sprintf` (in `formatOffset`), per-specifier `writeFormatted` closures, and byte-by-byte literal writes with stack-buffered `strconv.AppendInt`, direct digit formatting, and contiguous literal writes.
  - Replaced `strings.Repeat` + `strconv.Atoi` in `readFraction` with pure integer scaling.
  - Lazily cached immutable unnamed fixed-offset `*time.Location` entries for common 30-minute offsets (`-12:00` to `+14:00`) to avoid `time.FixedZone` allocations during `strptime`.

---

## Running Benchmarks

Run the full root benchmark suite:

```bash
go test -run='^$' -bench=. -benchmem -count=3 .
```

Run parser benchmarks:

```bash
go test -run='^$' -bench=. -benchmem -count=3 ./internal/bloblang/parser
```

Profile CPU and allocations for a specific benchmark:

```bash
go test -run='^$' -bench='BenchmarkQueryArrayOps' -cpuprofile=/tmp/cpu.prof -memprofile=/tmp/mem.prof .
go tool pprof -top -alloc_objects /tmp/mem.prof
go tool pprof -top -cum /tmp/cpu.prof
```
