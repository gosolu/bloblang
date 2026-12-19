package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

func TestBloblCLI(t *testing.T) {
	dir := t.TempDir()
	inputFile := filepath.Join(dir, "in.jsonl")
	mappingFile := filepath.Join(dir, "map.blobl")
	envFile := filepath.Join(dir, ".env")

	require.NoError(t, os.WriteFile(inputFile, []byte("{\"msg\":\"hello\"}\n"), 0o644))
	require.NoError(t, os.WriteFile(mappingFile, []byte("root.out = this.msg.uppercase()\nroot.from_env = env(\"BLOBL_TEST_VAR\")\nroot.z = this.msg.compress(\"zstd\").decompress(\"zstd\").string()\n"), 0o644))
	require.NoError(t, os.WriteFile(envFile, []byte("BLOBL_TEST_VAR=ok\n"), 0o644))

	var stdout, stderr bytes.Buffer
	app := newApp(&stdout, &stderr)
	err := app.Run([]string{"blobl", "-i", inputFile, "-f", mappingFile, "-e", envFile})
	require.NoError(t, err)
	assert.Empty(t, stderr.String())
	assert.JSONEq(t, `{"from_env":"ok","out":"HELLO","z":"hello"}`, stdout.String())
}

func TestBloblCLIInlineAndFlags(t *testing.T) {
	dir := t.TempDir()
	inputFile := filepath.Join(dir, "in.jsonl")
	envFile1 := filepath.Join(dir, "a.env")
	envFile2 := filepath.Join(dir, "b.env")

	require.NoError(t, os.WriteFile(inputFile, []byte("{\"msg\":\"hi\"}\n"), 0o644))
	require.NoError(t, os.WriteFile(envFile1, []byte("BLOBL_A=one\n"), 0o644))
	require.NoError(t, os.WriteFile(envFile2, []byte("BLOBL_B=two\n"), 0o644))

	var stdout, stderr bytes.Buffer
	app := newApp(&stdout, &stderr)
	err := app.Run([]string{
		"blobl",
		"--input", inputFile,
		"--pretty",
		"--threads", "2",
		"-e", envFile1,
		"--env-file", envFile2,
		`root.msg = this.msg + "-" + env("BLOBL_A") + "-" + env("BLOBL_B")`,
	})
	require.NoError(t, err)
	assert.Empty(t, stderr.String())
	assert.Equal(t, "{\n  \"msg\": \"hi-one-two\"\n}\n", stdout.String())
}

func TestBloblCLIHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	app := newApp(&stdout, &stderr)
	require.NoError(t, app.Run([]string{"blobl", "-h"}))
	assert.Contains(t, stderr.String(), "blobl [flags] [mapping]")

	stderr.Reset()
	require.NoError(t, app.Run([]string{"blobl", "server", "--help"}))
	assert.Contains(t, stderr.String(), "blobl server [flags]")
}

func TestBloblCLIInterleavedFlags(t *testing.T) {
	dir := t.TempDir()
	inputFile := filepath.Join(dir, "in.jsonl")
	require.NoError(t, os.WriteFile(inputFile, []byte("{\"msg\":\"hi\"}\n"), 0o644))

	var stdout, stderr bytes.Buffer
	app := newApp(&stdout, &stderr)
	err := app.Run([]string{
		"blobl",
		`root.msg = this.msg.uppercase()`,
		"-i", inputFile,
		"--pretty",
	})
	require.NoError(t, err)
	assert.Empty(t, stderr.String())
	assert.Equal(t, "{\n  \"msg\": \"HI\"\n}\n", stdout.String())

	// Unexpected extra positional argument returns an error.
	stdout.Reset()
	stderr.Reset()
	err = app.Run([]string{"blobl", "root = this", "extra"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unexpected extra argument")
}
