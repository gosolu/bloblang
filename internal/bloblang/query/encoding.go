package query

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"strings"
	"unicode"
	"unicode/utf8"
)

//------------------------------------------------------------------------------
// Z85 (ZeroMQ RFC 32)
//------------------------------------------------------------------------------

const z85Alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ.-:+=^!/*?&<>()[]{}@%$#"

var z85DecodeTable = func() [256]byte {
	var t [256]byte
	for i := range t {
		t[i] = 0xff
	}
	for i := 0; i < len(z85Alphabet); i++ {
		t[z85Alphabet[i]] = byte(i)
	}
	return t
}()

func z85Encode(src []byte) (string, error) {
	if len(src)%4 != 0 {
		return "", errors.New("z85: input length must be a multiple of 4")
	}
	dst := make([]byte, len(src)/4*5)
	di := 0
	for si := 0; si < len(src); si += 4 {
		v := binary.BigEndian.Uint32(src[si : si+4])
		for i := 4; i >= 0; i-- {
			dst[di+i] = z85Alphabet[v%85]
			v /= 85
		}
		di += 5
	}
	return string(dst), nil
}

func z85Decode(src []byte) ([]byte, error) {
	if len(src)%5 != 0 {
		return nil, errors.New("z85: input length must be a multiple of 5")
	}
	dst := make([]byte, len(src)/5*4)
	di := 0
	for si := 0; si < len(src); si += 5 {
		var v uint64
		for i := 0; i < 5; i++ {
			d := z85DecodeTable[src[si+i]]
			if d == 0xff {
				return nil, fmt.Errorf("z85: invalid byte %q at offset %d", src[si+i], si+i)
			}
			v = v*85 + uint64(d)
		}
		if v > math.MaxUint32 {
			return nil, fmt.Errorf("z85: decoded value overflows uint32 at offset %d", si)
		}
		binary.BigEndian.PutUint32(dst[di:di+4], uint32(v))
		di += 4
	}
	return dst, nil
}

//------------------------------------------------------------------------------
// XXHash64 (XXH64, seed 0)
//------------------------------------------------------------------------------

const (
	xxh64Prime1 uint64 = 11400714785074694791
	xxh64Prime2 uint64 = 14029467366897019727
	xxh64Prime3 uint64 = 1609587929392839161
	xxh64Prime4 uint64 = 9650029242287828579
	xxh64Prime5 uint64 = 2870177450012600261
)

func xxh64Round(acc, input uint64) uint64 {
	acc += input * xxh64Prime2
	acc = bits.RotateLeft64(acc, 31)
	return acc * xxh64Prime1
}

func xxh64MergeRound(acc, val uint64) uint64 {
	acc ^= xxh64Round(0, val)
	return acc*xxh64Prime1 + xxh64Prime4
}

func xxhash64Sum(b []byte) uint64 {
	n := len(b)
	var h uint64

	if n >= 32 {
		var seed uint64
		v1 := seed + xxh64Prime1 + xxh64Prime2
		v2 := seed + xxh64Prime2
		v3 := seed
		v4 := seed - xxh64Prime1

		for len(b) >= 32 {
			v1 = xxh64Round(v1, binary.LittleEndian.Uint64(b[0:8]))
			v2 = xxh64Round(v2, binary.LittleEndian.Uint64(b[8:16]))
			v3 = xxh64Round(v3, binary.LittleEndian.Uint64(b[16:24]))
			v4 = xxh64Round(v4, binary.LittleEndian.Uint64(b[24:32]))
			b = b[32:]
		}

		h = bits.RotateLeft64(v1, 1) +
			bits.RotateLeft64(v2, 7) +
			bits.RotateLeft64(v3, 12) +
			bits.RotateLeft64(v4, 18)
		h = xxh64MergeRound(h, v1)
		h = xxh64MergeRound(h, v2)
		h = xxh64MergeRound(h, v3)
		h = xxh64MergeRound(h, v4)
	} else {
		h = xxh64Prime5
	}

	h += uint64(n)

	for len(b) >= 8 {
		k1 := xxh64Round(0, binary.LittleEndian.Uint64(b[0:8]))
		h ^= k1
		h = bits.RotateLeft64(h, 27)*xxh64Prime1 + xxh64Prime4
		b = b[8:]
	}

	if len(b) >= 4 {
		h ^= uint64(binary.LittleEndian.Uint32(b[0:4])) * xxh64Prime1
		h = bits.RotateLeft64(h, 23)*xxh64Prime2 + xxh64Prime3
		b = b[4:]
	}

	for len(b) > 0 {
		h ^= uint64(b[0]) * xxh64Prime5
		h = bits.RotateLeft64(h, 11) * xxh64Prime1
		b = b[1:]
	}

	h ^= h >> 33
	h *= xxh64Prime2
	h ^= h >> 29
	h *= xxh64Prime3
	h ^= h >> 32
	return h
}

//------------------------------------------------------------------------------
// English Title Case
//------------------------------------------------------------------------------

func titleCaseString(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	inWord := false
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		nextIdx := i + size

		switch {
		case unicode.IsLetter(r):
			if !inWord {
				b.WriteRune(unicode.ToTitle(r))
				inWord = true
			} else {
				b.WriteRune(unicode.ToLower(r))
			}
		case unicode.IsNumber(r):
			b.WriteRune(r)
			inWord = true
		case unicode.In(r, unicode.Mn, unicode.Mc, unicode.Me, unicode.Cf):
			b.WriteRune(r)
		case (r == '\'' || r == '\u2019') && inWord:
			// Keep mid-word apostrophes (e.g. "don't" -> "Don't") inside the word
			// when followed by a letter or number.
			b.WriteRune(r)
			if nextIdx < len(s) {
				nextRune, _ := utf8.DecodeRuneInString(s[nextIdx:])
				if !unicode.IsLetter(nextRune) && !unicode.IsNumber(nextRune) {
					inWord = false
				}
			} else {
				inWord = false
			}
		default:
			b.WriteRune(r)
			inWord = false
		}

		i = nextIdx
	}

	return b.String()
}

func titleCaseBytes(b []byte) []byte {
	return []byte(titleCaseString(string(b)))
}
