// Copyright 2025 Redpanda Data, Inc.

package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/gosolu/bloblang/internal/gabs"

	"github.com/gosolu/bloblang/internal/bloblang"
	"github.com/gosolu/bloblang/internal/bloblang/mapping"
	"github.com/gosolu/bloblang/internal/bloblang/parser"
	"github.com/gosolu/bloblang/internal/bloblang/query"
	"github.com/gosolu/bloblang/internal/filepath"
	"github.com/gosolu/bloblang/internal/filepath/ifs"
	"github.com/gosolu/bloblang/internal/message"
	"github.com/gosolu/bloblang/internal/value"
)

type stringSliceFlag []string

func (s *stringSliceFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringSliceFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

type runConfig struct {
	threads        int
	raw            bool
	pretty         bool
	file           string
	input          string
	maxTokenLength int
	envFiles       stringSliceFlag
}

type app struct {
	stdout io.Writer
	stderr io.Writer
}

func newApp(stdout, stderr io.Writer) *app {
	return &app{
		stdout: stdout,
		stderr: stderr,
	}
}

func (a *app) Run(args []string) error {
	if len(args) > 0 {
		args = args[1:]
	}

	var cfg runConfig
	fs := flag.NewFlagSet("blobl", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	fs.IntVar(&cfg.threads, "threads", 1, "the number of processing threads to use, when >1 ordering is no longer guaranteed.")
	fs.IntVar(&cfg.threads, "t", 1, "shorthand for --threads")
	fs.BoolVar(&cfg.raw, "raw", false, "consume raw strings.")
	fs.BoolVar(&cfg.raw, "r", false, "shorthand for --raw")
	fs.BoolVar(&cfg.pretty, "pretty", false, "pretty-print output.")
	fs.BoolVar(&cfg.pretty, "p", false, "shorthand for --pretty")
	fs.StringVar(&cfg.file, "file", "", "execute a mapping from a file.")
	fs.StringVar(&cfg.file, "f", "", "shorthand for --file")
	fs.StringVar(&cfg.input, "input", "", "read input from a file instead of stdin.")
	fs.StringVar(&cfg.input, "i", "", "shorthand for --input")
	fs.IntVar(&cfg.maxTokenLength, "max-token-length", bufio.MaxScanTokenSize, "set the buffer size for document lines.")
	fs.Var(&cfg.envFiles, "env-file", "import environment variables from a dotenv file.")
	fs.Var(&cfg.envFiles, "e", "shorthand for --env-file")
	fs.Usage = func() {
		fmt.Fprintf(a.stderr, `Usage:
  blobl [flags] [mapping]
  blobl server [flags]

Execute a Bloblang mapping on documents consumed via stdin or file:

  cat documents.jsonl | blobl 'foo.bar.map_each(this.uppercase())'
  echo '{"foo":"bar"}' | blobl -f ./mapping.blobl
  blobl -i input.jsonl -f ./mapping.blobl

Flags:
  -t, --threads int          the number of processing threads to use, when >1 ordering is no longer guaranteed (default 1)
  -r, --raw                  consume raw strings
  -p, --pretty               pretty-print output
  -f, --file string          execute a mapping from a file
  -i, --input string         read input from a file instead of stdin
      --max-token-length int set the buffer size for document lines (default %d)
  -e, --env-file string      import environment variables from a dotenv file (repeatable)
  -h, --help                 show help

Commands:
  server                     run a local web server hosting the Bloblang editor app
`, bufio.MaxScanTokenSize)
	}

	posArgs, err := parseInterleavedFlags(fs, args, true)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if err := applyEnvFiles(cfg.envFiles); err != nil {
		return err
	}

	if len(posArgs) > 0 && posArgs[0] == "server" {
		return a.runServerCmd(posArgs[1:])
	}

	if len(posArgs) > 1 {
		return fmt.Errorf("unexpected extra argument %q", posArgs[1])
	}

	var mappingArg string
	if len(posArgs) > 0 {
		mappingArg = posArgs[0]
	}
	return run(cfg, mappingArg, a.stdout, a.stderr)
}

// parseInterleavedFlags parses flags with fs even when they appear after
// positional arguments. When stopAtSubcommand is true and the first positional
// argument is "server", remaining arguments are returned unparsed for the
// subcommand's own FlagSet.
func parseInterleavedFlags(fs *flag.FlagSet, args []string, stopAtSubcommand bool) ([]string, error) {
	var posArgs []string
	cur := args
	for len(cur) > 0 {
		if err := fs.Parse(cur); err != nil {
			return nil, err
		}
		rem := fs.Args()
		if len(rem) == 0 {
			break
		}
		consumed := len(cur) - len(rem)
		if consumed > 0 && cur[consumed-1] == "--" {
			posArgs = append(posArgs, rem...)
			break
		}
		if stopAtSubcommand && len(posArgs) == 0 && rem[0] == "server" {
			posArgs = append(posArgs, rem...)
			break
		}
		posArgs = append(posArgs, rem[0])
		cur = rem[1:]
	}
	return posArgs, nil
}

func (a *app) runServerCmd(args []string) error {
	var cfg serverConfig
	fs := flag.NewFlagSet("blobl server", flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	fs.StringVar(&cfg.host, "host", "localhost", "the host to bind to.")
	fs.StringVar(&cfg.port, "port", "4195", "the port to bind to.")
	fs.StringVar(&cfg.port, "p", "4195", "shorthand for --port")
	fs.BoolVar(&cfg.noOpen, "no-open", false, "do not open the app in the browser automatically.")
	fs.BoolVar(&cfg.noOpen, "n", false, "shorthand for --no-open")
	fs.StringVar(&cfg.mappingFile, "mapping-file", "", "an optional path to a mapping file to load as the initial mapping within the app.")
	fs.StringVar(&cfg.mappingFile, "m", "", "shorthand for --mapping-file")
	fs.StringVar(&cfg.inputFile, "input-file", "", "an optional path to an input file to load as the initial input to the mapping within the app.")
	fs.StringVar(&cfg.inputFile, "i", "", "shorthand for --input-file")
	fs.BoolVar(&cfg.write, "write", false, "write changes back to the mapping and/or input file.")
	fs.BoolVar(&cfg.write, "w", false, "shorthand for --write")
	fs.Usage = func() {
		fmt.Fprint(a.stderr, `Usage:
  blobl server [flags]

Run a local web server providing an interactive app for writing and testing
Bloblang mappings. Intended for local debugging only; do NOT expose to the internet.

Flags:
      --host string          the host to bind to (default "localhost")
  -p, --port string          the port to bind to (default "4195")
  -n, --no-open              do not open the app in the browser automatically
  -m, --mapping-file string  initial mapping file to load
  -i, --input-file string    initial input file to load
  -w, --write                write edits back to the mapping and/or input file
  -h, --help                 show help
`)
	}

	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	return runServer(cfg)
}

func applyEnvFiles(envFiles []string) error {
	dotEnvPaths, err := filepath.Globs(ifs.OS(), envFiles)
	if err != nil {
		return fmt.Errorf("failed to resolve env file glob pattern: %w", err)
	}
	for _, dotEnvFile := range dotEnvPaths {
		dotEnvBytes, err := ifs.ReadFile(ifs.OS(), dotEnvFile)
		if err != nil {
			return fmt.Errorf("failed to read dotenv file: %w", err)
		}
		vars, err := parser.ParseDotEnvFile(dotEnvBytes)
		if err != nil {
			return fmt.Errorf("failed to parse dotenv file: %w", err)
		}
		for k, v := range vars {
			if err = os.Setenv(k, v); err != nil {
				return fmt.Errorf("failed to set env var '%v': %w", k, err)
			}
		}
	}
	return nil
}

type execCache struct {
	msg  message.Batch
	vars map[string]any
}

func newExecCache() *execCache {
	return &execCache{
		msg:  message.QuickBatch([][]byte{[]byte(nil)}),
		vars: map[string]any{},
	}
}

func (e *execCache) executeMapping(exec *mapping.Executor, rawInput, prettyOutput bool, input []byte) (string, error) {
	e.msg.Get(0).SetBytes(input)

	var valuePtr *any
	var parseErr error

	lazyValue := func() *any {
		if valuePtr == nil && parseErr == nil {
			if rawInput {
				var value any = input
				valuePtr = &value
			} else {
				if jObj, err := e.msg.Get(0).AsStructured(); err == nil {
					valuePtr = &jObj
				} else {
					if errors.Is(err, message.ErrMessagePartNotExist) {
						parseErr = errors.New("message is empty")
					} else {
						parseErr = fmt.Errorf("parse as json: %w", err)
					}
				}
			}
		}
		return valuePtr
	}

	for k := range e.vars {
		delete(e.vars, k)
	}

	var result any = value.Nothing(nil)
	err := exec.ExecOnto(query.FunctionContext{
		Maps:     exec.Maps(),
		Vars:     e.vars,
		MsgBatch: e.msg,
		NewMeta:  e.msg.Get(0),
		NewValue: &result,
	}.WithValueFunc(lazyValue), mapping.AssignmentContext{
		Vars:  e.vars,
		Meta:  e.msg.Get(0),
		Value: &result,
	})
	if err != nil {
		var ctxErr query.ErrNoContext
		if parseErr != nil && errors.As(err, &ctxErr) {
			if ctxErr.FieldName != "" {
				err = fmt.Errorf("unable to reference message as structured (with 'this.%v'): %w", ctxErr.FieldName, parseErr)
			} else {
				err = fmt.Errorf("unable to reference message as structured (with 'this'): %w", parseErr)
			}
		}
		return "", err
	}

	var resultStr string
	switch t := result.(type) {
	case string:
		resultStr = t
	case []byte:
		resultStr = string(t)
	case value.Delete:
		return "", nil
	case value.Nothing:
		// Do not change the original contents
		if v := lazyValue(); v != nil {
			gObj := gabs.Wrap(v)
			if prettyOutput {
				resultStr = gObj.StringIndent("", "  ")
			} else {
				resultStr = gObj.String()
			}
		} else {
			resultStr = string(input)
		}
	default:
		gObj := gabs.Wrap(result)
		if prettyOutput {
			resultStr = gObj.StringIndent("", "  ")
		} else {
			resultStr = gObj.String()
		}
	}

	return resultStr, nil
}

func run(cfg runConfig, mappingArg string, stdout, stderr io.Writer) error {
	t := max(cfg.threads, 1)
	raw := cfg.raw
	pretty := cfg.pretty
	file := cfg.file
	mb := []byte(mappingArg)

	if file != "" {
		if len(mb) > 0 {
			return errors.New("invalid flags, unable to execute both a file mapping and an inline mapping")
		}
		mappingBytes, err := ifs.ReadFile(ifs.OS(), file)
		if err != nil {
			return fmt.Errorf("failed to read mapping file: %w", err)
		}
		mb = mappingBytes
	}

	mb, err := replaceEnvVariables(context.Background(), mb, func(_ context.Context, k string) (string, bool) {
		return os.LookupEnv(k)
	})
	if err != nil {
		return fmt.Errorf("failed to replace env vars: %s", err)
	}

	mappingStr := string(mb)

	bEnv := bloblang.NewEnvironment().WithImporterRelativeToFile(file)
	exec, err := bEnv.NewMapping(mappingStr)
	if err != nil {
		if perr, ok := err.(*parser.Error); ok {
			return fmt.Errorf("failed to parse mapping: %v", perr.ErrorAtPositionStructured("", []rune(mappingStr)))
		}
		return errors.New(err.Error())
	}

	inputsChan := make(chan []byte)
	var (
		wg      sync.WaitGroup
		readErr error
	)

	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(inputsChan)

		var r io.Reader = os.Stdin
		if cfg.input != "" {
			f, err := os.Open(cfg.input)
			if err != nil {
				readErr = fmt.Errorf("failed to open input file: %w", err)
				return
			}
			defer f.Close()
			r = f
		}
		scanner := bufio.NewScanner(r)
		scanner.Buffer(nil, cfg.maxTokenLength)
		for scanner.Scan() {
			input := make([]byte, len(scanner.Bytes()))
			copy(input, scanner.Bytes())
			inputsChan <- input
		}
		readErr = scanner.Err()
	}()

	var mu sync.Mutex

	for i := 0; i < t; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			execCache := newExecCache()
			for input := range inputsChan {
				res, err := execCache.executeMapping(exec, raw, pretty, input)

				mu.Lock()
				if err != nil {
					fmt.Fprintf(stderr, "failed to execute map: %v\n", err)
				} else {
					fmt.Fprintln(stdout, res)
				}
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	return readErr
}
