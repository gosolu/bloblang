package query

import (
	"testing"

	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

func TestZ85Helper(t *testing.T) {
	// ZeroMQ RFC 32 test vector: 0x86 0x4F 0xD2 0x6F 0xB5 0x59 0xF7 0x5B -> HelloWorld
	rfcBytes := []byte{0x86, 0x4F, 0xD2, 0x6F, 0xB5, 0x59, 0xF7, 0x5B}
	enc, err := z85Encode(rfcBytes)
	require.NoError(t, err)
	assert.Equal(t, "HelloWorld", enc)

	dec, err := z85Decode([]byte("HelloWorld"))
	require.NoError(t, err)
	assert.Equal(t, rfcBytes, dec)

	enc, err = z85Encode([]byte("hello world!"))
	require.NoError(t, err)
	assert.Equal(t, "xK#0@zY<mxA+]nf", enc)

	dec, err = z85Decode([]byte("xK#0@zY<mxA+]nf"))
	require.NoError(t, err)
	assert.Equal(t, []byte("hello world!"), dec)

	_, err = z85Encode([]byte("abc"))
	require.Error(t, err)

	_, err = z85Decode([]byte("abcd"))
	require.Error(t, err)

	_, err = z85Decode([]byte("~~~~~"))
	require.Error(t, err)

	// Overflow check: "#####" = 84*(85^4+85^3+85^2+85+1) = 4437053124 > MaxUint32 (4294967295)
	_, err = z85Decode([]byte("#####"))
	require.Error(t, err)
}

func TestXXHash64Helper(t *testing.T) {
	tests := []struct {
		input string
		want  uint64
	}{
		{input: "", want: 0xef46db3751d8e999},
		{input: "a", want: 0xd24ec4f1a98c6e5b},
		{input: "abcd", want: 0xde0327b0d25d92cc},
		{input: "hello world", want: 5020219685658847592},
		{input: "The quick brown fox jumps over the lazy dog", want: 0x0b242d361fda71bc},
		{input: "0123456789abcdef0123456789abcdef", want: 0x642a94958e71e6c5},
	}

	for _, tc := range tests {
		assert.Equal(t, tc.want, xxhash64Sum([]byte(tc.input)), "input=%q", tc.input)
	}
}

func TestTitleCaseHelper(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{input: "the foo bar", want: "The Foo Bar"},
		{input: "HELLO WORLD", want: "Hello World"},
		{input: "alice smith", want: "Alice Smith"},
		{input: "don't stop believing", want: "Don't Stop Believing"},
		{input: "hello-world_test", want: "Hello-World_Test"},
		{input: "café naïve", want: "Café Naïve"},
		{input: "2nd place", want: "2nd Place"},
		{input: "", want: ""},
	}

	for _, tc := range tests {
		assert.Equal(t, tc.want, titleCaseString(tc.input), "input=%q", tc.input)
		assert.Equal(t, []byte(tc.want), titleCaseBytes([]byte(tc.input)), "bytes input=%q", tc.input)
	}
}
