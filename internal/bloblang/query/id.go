package query

import (
	"crypto/rand"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strings"
	"sync"
	"time"
)

// uuidValue represents a 128-bit RFC 4122 / RFC 9562 UUID.
type uuidValue [16]byte

var (
	uuidNil           uuidValue
	uuidNamespaceDNS  = uuidValue{0x6b, 0xa7, 0xb8, 0x10, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	uuidNamespaceURL  = uuidValue{0x6b, 0xa7, 0xb8, 0x11, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	uuidNamespaceOID  = uuidValue{0x6b, 0xa7, 0xb8, 0x12, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
	uuidNamespaceX500 = uuidValue{0x6b, 0xa7, 0xb8, 0x14, 0x9d, 0xad, 0x11, 0xd1, 0x80, 0xb4, 0x00, 0xc0, 0x4f, 0xd4, 0x30, 0xc8}
)

func (u uuidValue) version() byte {
	return u[6] >> 4
}

func (u uuidValue) String() string {
	var buf [36]byte
	hex.Encode(buf[0:8], u[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], u[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], u[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], u[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], u[10:16])
	return string(buf[:])
}

func parseUUID(s string) (uuidValue, error) {
	var u uuidValue
	raw := s
	switch len(raw) {
	case 32:
		if _, err := hex.Decode(u[:], []byte(raw)); err != nil {
			return uuidNil, fmt.Errorf("invalid uuid %q: %w", s, err)
		}
		return u, nil
	case 36:
		// Canonical xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx
	case 38:
		if raw[0] != '{' || raw[37] != '}' {
			return uuidNil, fmt.Errorf("invalid uuid %q", s)
		}
		raw = raw[1:37]
	case 45:
		if !strings.EqualFold(raw[:9], "urn:uuid:") {
			return uuidNil, fmt.Errorf("invalid uuid %q", s)
		}
		raw = raw[9:]
	default:
		return uuidNil, fmt.Errorf("invalid uuid length %d: %q", len(s), s)
	}

	if raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return uuidNil, fmt.Errorf("invalid uuid format: %q", s)
	}

	var src [32]byte
	copy(src[0:8], raw[0:8])
	copy(src[8:12], raw[9:13])
	copy(src[12:16], raw[14:18])
	copy(src[16:20], raw[19:23])
	copy(src[20:32], raw[24:36])

	if _, err := hex.Decode(u[:], src[:]); err != nil {
		return uuidNil, fmt.Errorf("invalid uuid %q: %w", s, err)
	}
	return u, nil
}

func newUUIDV4() (uuidValue, error) {
	var u uuidValue
	if _, err := rand.Read(u[:]); err != nil {
		return uuidNil, err
	}
	u[6] = (u[6] & 0x0f) | 0x40
	u[8] = (u[8] & 0x3f) | 0x80
	return u, nil
}

func newUUIDV5(ns uuidValue, name string) uuidValue {
	h := sha1.New()
	h.Write(ns[:])
	h.Write([]byte(name))
	var sum [sha1.Size]byte
	h.Sum(sum[:0])

	var u uuidValue
	copy(u[:], sum[:16])
	u[6] = (u[6] & 0x0f) | 0x50
	u[8] = (u[8] & 0x3f) | 0x80
	return u
}

const (
	maxV7Counter      uint16 = 0x0fff
	v7CounterSeedMask uint16 = 0x07ff
	maxV7Timestamp    uint64 = 1<<48 - 1
)

type uuidV7Gen struct {
	mu              sync.Mutex
	lastRequestedMs uint64
	lastMs          uint64
	counter         uint16
	seeded          bool
}

var defaultUUIDV7Gen = &uuidV7Gen{}

func seedV7Counter() (uint16, error) {
	var buf [2]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(buf[:]) & v7CounterSeedMask, nil
}

func (g *uuidV7Gen) nextSequence(ms uint64, clampBackwards bool) (uint64, uint16, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.seeded || ms > g.lastMs || (!clampBackwards && ms < g.lastRequestedMs) {
		counter, err := seedV7Counter()
		if err != nil {
			return 0, 0, err
		}
		g.seeded = true
		g.lastMs, g.lastRequestedMs, g.counter = ms, ms, counter
		return ms, counter, nil
	}

	if g.counter >= maxV7Counter {
		counter, err := seedV7Counter()
		if err != nil {
			return 0, 0, err
		}
		if g.lastMs < maxV7Timestamp {
			g.lastMs++
		}
		g.counter = counter
	} else {
		g.counter++
	}
	g.lastRequestedMs = ms
	return g.lastMs, g.counter, nil
}

func (g *uuidV7Gen) newV7(t time.Time, clampBackwards bool) (uuidValue, error) {
	var u uuidValue

	atMs := min(uint64(max(t.UnixMilli(), 0)), maxV7Timestamp)
	ms, counter, err := g.nextSequence(atMs, clampBackwards)
	if err != nil {
		return uuidNil, err
	}

	u[0] = byte(ms >> 40)
	u[1] = byte(ms >> 32)
	u[2] = byte(ms >> 24)
	u[3] = byte(ms >> 16)
	u[4] = byte(ms >> 8)
	u[5] = byte(ms)

	binary.BigEndian.PutUint16(u[6:8], counter)
	u[6] = (u[6] & 0x0f) | 0x70

	if _, err := rand.Read(u[8:16]); err != nil {
		return uuidNil, err
	}
	u[8] = (u[8] & 0x3f) | 0x80
	return u, nil
}

func newUUIDV7() (uuidValue, error) {
	return defaultUUIDV7Gen.newV7(time.Now(), true)
}

func newUUIDV7AtTime(t time.Time) (uuidValue, error) {
	return defaultUUIDV7Gen.newV7(t, false)
}

func uuidV7Timestamp(u uuidValue) (time.Time, error) {
	if u.version() != 7 {
		return time.Time{}, fmt.Errorf("uuid version %d is not version 7", u.version())
	}
	ms := int64(u[0])<<40 |
		int64(u[1])<<32 |
		int64(u[2])<<24 |
		int64(u[3])<<16 |
		int64(u[4])<<8 |
		int64(u[5])
	return time.UnixMilli(ms), nil
}

//------------------------------------------------------------------------------

const (
	nanoidDefaultAlphabet = "_-0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	nanoidDefaultSize     = 21
)

func generateNanoidDefault(size int) (string, error) {
	if size < 0 {
		return "", errors.New("negative id length")
	}
	if size == 0 {
		return "", nil
	}
	return generateNanoid(nanoidDefaultAlphabet, size)
}

func generateNanoid(alphabet string, size int) (string, error) {
	chars := []rune(alphabet)
	if len(chars) == 0 || len(chars) > 255 {
		return "", errors.New("nanoid alphabet must contain between 1 and 255 characters")
	}
	if size <= 0 {
		return "", errors.New("size must be positive integer")
	}
	if len(chars) == 1 {
		out := make([]rune, size)
		for i := range out {
			out[i] = chars[0]
		}
		return string(out), nil
	}

	mask := (1 << bits.Len(uint(len(chars)-1))) - 1
	step := max(int(math.Ceil(1.6*float64(mask*size)/float64(len(chars)))), 1)

	out := make([]rune, size)
	buf := make([]byte, step)
	for i := 0; i < size; {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		for _, b := range buf {
			idx := int(b) & mask
			if idx < len(chars) {
				out[i] = chars[idx]
				i++
				if i == size {
					break
				}
			}
		}
	}
	return string(out), nil
}

//------------------------------------------------------------------------------

const (
	ksuidEpoch  int64 = 1400000000
	ksuidStrLen       = 27
	base62Chars       = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

func generateKSUID() (string, error) {
	return generateKSUIDAtTime(time.Now())
}

func generateKSUIDAtTime(t time.Time) (string, error) {
	var raw [20]byte
	ts := uint32(t.UTC().Unix() - ksuidEpoch)
	binary.BigEndian.PutUint32(raw[0:4], ts)
	if _, err := rand.Read(raw[4:]); err != nil {
		return "", err
	}
	return encodeKSUID(raw), nil
}

func encodeKSUID(raw [20]byte) string {
	const srcBase uint64 = 1 << 32
	const dstBase uint64 = 62

	parts := [5]uint32{
		binary.BigEndian.Uint32(raw[0:4]),
		binary.BigEndian.Uint32(raw[4:8]),
		binary.BigEndian.Uint32(raw[8:12]),
		binary.BigEndian.Uint32(raw[12:16]),
		binary.BigEndian.Uint32(raw[16:20]),
	}

	var dst [ksuidStrLen]byte
	for i := range dst {
		dst[i] = '0'
	}

	bp := parts[:]
	pos := ksuidStrLen
	for len(bp) > 0 {
		var rem uint64
		var qLen int
		for _, c := range bp {
			val := uint64(c) + rem*srcBase
			digit := uint32(val / dstBase)
			rem = val % dstBase
			if qLen > 0 || digit != 0 {
				bp[qLen] = digit
				qLen++
			}
		}
		pos--
		dst[pos] = base62Chars[rem]
		bp = bp[:qLen]
	}

	return string(dst[:])
}
