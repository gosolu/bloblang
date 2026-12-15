package query

import (
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUUIDHelpers(t *testing.T) {
	u4, err := newUUIDV4()
	require.NoError(t, err)
	assert.Equal(t, byte(4), u4.version())
	assert.Equal(t, byte(0x80), u4[8]&0xc0)
	parsed4, err := parseUUID(u4.String())
	require.NoError(t, err)
	assert.Equal(t, u4, parsed4)

	// RFC 4122 / known vectors
	assert.Equal(t, "feb54431-301b-52bb-a6dd-e1e93e81bb9e", newUUIDV5(uuidNil, "example").String())
	assert.Equal(t, "823a2f73-a936-56c3-b8b4-03641bd74f35", newUUIDV5(uuidNamespaceDNS, "hello world").String())
	assert.Equal(t, "7b3d66ac-cb60-5154-8edf-0bcfd0c418b3", newUUIDV5(uuidNamespaceURL, "hello world").String())
	assert.Equal(t, "25024589-1a7c-5625-bdb2-81143473d4d3", newUUIDV5(uuidNamespaceOID, "hello world").String())
	assert.Equal(t, "dbd9b896-6d7c-5852-895c-ecc5735cf874", newUUIDV5(uuidNamespaceX500, "hello world").String())

	// Alternative parse formats supported by gofrs/uuid
	for _, s := range []string{
		"77f836b7-9f61-46c0-851e-9b6ca3535e69",
		"{77f836b7-9f61-46c0-851e-9b6ca3535e69}",
		"urn:uuid:77f836b7-9f61-46c0-851e-9b6ca3535e69",
		"77f836b79f6146c0851e9b6ca3535e69",
	} {
		parsed, err := parseUUID(s)
		require.NoError(t, err, s)
		assert.Equal(t, "a0d220eb-18f1-50ca-b888-86aa5b604edf", newUUIDV5(parsed, "example").String())
	}

	_, err = parseUUID("not valid")
	require.Error(t, err)

	// UUIDv7 timestamp roundtrip
	ts := time.Now().Add(-3 * time.Hour)
	u7, err := newUUIDV7AtTime(ts)
	require.NoError(t, err)
	assert.Equal(t, byte(7), u7.version())
	gotTS, err := uuidV7Timestamp(u7)
	require.NoError(t, err)
	assert.Equal(t, ts.Truncate(time.Millisecond), gotTS)
}

func TestNanoidHelper(t *testing.T) {
	id, err := generateNanoid(nanoidDefaultAlphabet, nanoidDefaultSize)
	require.NoError(t, err)
	assert.Len(t, id, 21)
	for _, r := range id {
		assert.True(t, strings.ContainsRune(nanoidDefaultAlphabet, r))
	}

	id, err = generateNanoid("abcde", 54)
	require.NoError(t, err)
	assert.Len(t, id, 54)
	for _, r := range id {
		assert.True(t, strings.ContainsRune("abcde", r))
	}

	id, err = generateNanoid("a", 5)
	require.NoError(t, err)
	assert.Equal(t, "aaaaa", id)

	id, err = generateNanoid("abc", 0)
	require.NoError(t, err)
	assert.Equal(t, "", id)

	_, err = generateNanoid("", 5)
	require.Error(t, err)

	_, err = generateNanoid("abc", -1)
	require.Error(t, err)
}

func TestKSUIDHelper(t *testing.T) {
	// Known Segment KSUID test vectors:
	// Zero KSUID -> 27 '0's
	var zero [20]byte
	assert.Equal(t, "000000000000000000000000000", encodeKSUID(zero))

	// Max KSUID (all 0xff) -> "aWgEPTl1tmebfsQzFP4bxwgy80V"
	var maxBytes [20]byte
	for i := range maxBytes {
		maxBytes[i] = 0xff
	}
	assert.Equal(t, "aWgEPTl1tmebfsQzFP4bxwgy80V", encodeKSUID(maxBytes))

	// Official Segment example: hex 0669F7EFB5A1CD34B5F99D1154FB6853345C9735 -> 0ujtsYcgvSTl8PAuAdqWYSMnLOv
	rawHex, err := hex.DecodeString("0669F7EFB5A1CD34B5F99D1154FB6853345C9735")
	require.NoError(t, err)
	var sample [20]byte
	copy(sample[:], rawHex)
	assert.Equal(t, "0ujtsYcgvSTl8PAuAdqWYSMnLOv", encodeKSUID(sample))

	// Lexicographical time ordering
	t1 := time.Unix(1700000000, 0)
	t2 := time.Unix(1700000005, 0)
	k1, err := generateKSUIDAtTime(t1)
	require.NoError(t, err)
	k2, err := generateKSUIDAtTime(t2)
	require.NoError(t, err)
	assert.Len(t, k1, 27)
	assert.Len(t, k2, 27)
	assert.Less(t, k1, k2)
}
