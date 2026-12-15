package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
