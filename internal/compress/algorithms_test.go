package compress

import (
	"bytes"
	"encoding/base64"
	"io"
	"testing"

	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

func TestCompressionRoundTrip(t *testing.T) {
	payload := bytes.Repeat([]byte("The quick brown fox jumps over the lazy dog. "), 32)

	for _, alg := range CompressionAlgsList() {
		t.Run(alg, func(t *testing.T) {
			compFn, err := StrToCompressFunc(alg)
			require.NoError(t, err)
			decompFn, err := StrToDecompressFunc(alg)
			require.NoError(t, err)

			compressed, err := compFn(-1, payload)
			require.NoError(t, err)
			assert.NotEqual(t, payload, compressed)

			decompressed, err := decompFn(compressed)
			require.NoError(t, err)
			assert.Equal(t, payload, decompressed)

			// Verify streaming writer/reader path as well.
			known, err := strToCompressAlg(alg)
			require.NoError(t, err)
			if known.CompressWriter != nil && known.DecompressReader != nil {
				var buf bytes.Buffer
				w, err := known.CompressWriter(-1, &buf)
				require.NoError(t, err)
				_, err = w.Write(payload)
				require.NoError(t, err)
				if c, ok := w.(io.Closer); ok {
					require.NoError(t, c.Close())
				}

				r, err := known.DecompressReader(&buf)
				require.NoError(t, err)
				out, err := io.ReadAll(r)
				require.NoError(t, err)
				if c, ok := r.(io.Closer); ok {
					require.NoError(t, c.Close())
				}
				assert.Equal(t, payload, out)
			}
		})
	}
}

func TestBzip2Decompress(t *testing.T) {
	// bzip2("hello world\n")
	raw, err := base64.StdEncoding.DecodeString("QlpoOTFBWSZTWU7s6DYAAAJRgAAQQAAGRJCAIAAxBkxBAaeppYC7lDH4u5IpwoSCd2dBsA==")
	require.NoError(t, err)

	decompFn, err := StrToDecompressFunc("bzip2")
	require.NoError(t, err)

	out, err := decompFn(raw)
	require.NoError(t, err)
	assert.Equal(t, []byte("hello world\n"), out)

	// bzip2 does not support compression.
	_, err = StrToCompressFunc("bzip2")
	require.Error(t, err)
}

func TestUnknownAlgorithmAndLists(t *testing.T) {
	assert.Equal(t, []string{"flate", "gzip", "pgzip", "snappy", "zlib", "zstd"}, CompressionAlgsList())
	assert.Equal(t, []string{"bzip2", "flate", "gzip", "pgzip", "snappy", "zlib", "zstd"}, DecompressionAlgsList())

	_, err := StrToCompressFunc("unknown")
	require.Error(t, err)

	_, err = StrToDecompressFunc("unknown")
	require.Error(t, err)

	_, err = strToDecompressReader("unknown")
	require.Error(t, err)
}
