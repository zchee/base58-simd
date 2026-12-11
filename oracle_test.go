// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import (
	"math/big"
	"testing"
)

var bigRadix = big.NewInt(58)

// referenceEncode is the test-only big.Int oracle.
func referenceEncode(src []byte) string {
	zeros := 0
	for zeros < len(src) && src[zeros] == 0 {
		zeros++
	}
	x := new(big.Int).SetBytes(src[zeros:])
	var digits []byte
	m := new(big.Int)
	for x.Sign() > 0 {
		x.DivMod(x, bigRadix, m)
		digits = append(digits, Alphabet[m.Int64()])
	}
	for i, j := 0, len(digits)-1; i < j; i, j = i+1, j-1 {
		digits[i], digits[j] = digits[j], digits[i]
	}
	out := make([]byte, zeros+len(digits))
	for i := 0; i < zeros; i++ {
		out[i] = Alphabet[0]
	}
	copy(out[zeros:], digits)
	return string(out)
}

// referenceDecode is the test-only big.Int oracle.
func referenceDecode(s string) ([]byte, error) {
	for i := 0; i < len(s); i++ {
		if decodeTable[s[i]] < 0 {
			return nil, InvalidCharacterError{Char: s[i], Index: i}
		}
	}
	zeros := 0
	for zeros < len(s) && s[zeros] == Alphabet[0] {
		zeros++
	}
	x := new(big.Int)
	d := new(big.Int)
	for i := zeros; i < len(s); i++ {
		v := decodeTable[s[i]]
		x.Mul(x, bigRadix)
		x.Add(x, d.SetInt64(int64(v)))
	}
	body := x.Bytes()
	out := make([]byte, zeros+len(body))
	copy(out[zeros:], body)
	return out, nil
}

func TestDecodeTableConsistent(t *testing.T) {
	seen := [58]bool{}
	count := 0
	for b := 0; b < 256; b++ {
		v := decodeTable[b]
		if v >= 0 {
			if Alphabet[v] != byte(b) {
				t.Fatalf("decodeTable[%q]=%d, but Alphabet[%d]=%q", byte(b), v, v, Alphabet[v])
			}
			seen[v] = true
			count++
		}
	}
	if count != 58 {
		t.Fatalf("decodeTable mapped %d chars, want 58", count)
	}
	for i, ok := range seen {
		if !ok {
			t.Fatalf("digit %d missing from decodeTable", i)
		}
	}
}

func TestOracleVectors(t *testing.T) {
	pinned := []struct{ in, want string }{
		{"", ""},
		{"Hello World!", "2NEpo7TZRRrLZSi2U"},
		{"The quick brown fox jumps over the lazy dog.", "USm3fpXnKG5EUBx2ndxBDMPVciP5hGey2Jh4NDv6gmeo1LkMeiKrLJUUBk6Z"},
		{"hello world", "StV1DL6CwTryKyV"},
		{"abc", "ZiCa"},
		{"\x00", "1"},
		{"\x00\x00", "11"},
		{"\x01", "2"},
		{"\x00\x00\x28\x7f\xb4\xcd", "11233QC4"},
	}
	for _, c := range pinned {
		if got := referenceEncode([]byte(c.in)); got != c.want {
			t.Errorf("referenceEncode(%x) = %q, want %q", c.in, got, c.want)
		}
		back, err := referenceDecode(c.want)
		if err != nil {
			t.Fatalf("referenceDecode(%q): %v", c.want, err)
		}
		if string(back) != c.in {
			t.Errorf("referenceDecode(%q) = %x, want %x", c.want, back, c.in)
		}
	}
	var zeros [32]byte
	if got := referenceEncode(zeros[:]); got != "11111111111111111111111111111111" {
		t.Errorf("all-zero encode = %q", got)
	}
}
