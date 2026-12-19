// Copyright 2025 Redpanda Data, Inc.

package bloblang_test

import (
	"fmt"
	"testing"

	"github.com/gosolu/bloblang"
	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

func TestCompressionDecompression(t *testing.T) {
	seen := map[string]struct{}{}
	for _, alg := range []string{`flate`, `gzip`, `pgzip`, `snappy`, `zlib`, `zstd`} {
		exec, err := bloblang.Parse(fmt.Sprintf(`root = this.compress(algorithm: "%v")`, alg))
		require.NoError(t, err)

		input := []byte("hello world this is a really long string")

		compressed, err := exec.Query(input)
		require.NoError(t, err)

		compressedBytes, ok := compressed.([]byte)
		require.True(t, ok)

		if alg != "pgzip" {
			_, exists := seen[string(compressedBytes)]
			require.False(t, exists)
			seen[string(compressedBytes)] = struct{}{}
		}

		assert.NotEqual(t, input, compressed)
		assert.Greater(t, len(compressedBytes), 1)

		exec, err = bloblang.Parse(fmt.Sprintf(`root = this.decompress(algorithm: "%v")`, alg))
		require.NoError(t, err)

		decompressed, err := exec.Query(compressed)
		require.NoError(t, err)

		assert.Equal(t, input, decompressed)
	}
}
