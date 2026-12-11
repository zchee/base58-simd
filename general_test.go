// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import (
	"errors"
	"math/rand"
	"testing"
)

func TestEncodeGeneralMatchesOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for n := 0; n <= 300; n++ {
		for _, z := range []int{0, 1, n / 2, n} {
			if z > n {
				continue
			}
			src := make([]byte, n)
			rng.Read(src)
			for i := 0; i < z; i++ {
				src[i] = 0
			}
			if n > 0 && z < n && src[z] == 0 {
				src[z] = 1
			}
			got := Encode(src)
			want := referenceEncode(src)
			if got != want {
				t.Fatalf("Encode len=%d zeros=%d:\n got %q\nwant %q", n, z, got, want)
			}
			appended := AppendEncode([]byte("prefix:"), src)
			if string(appended) != "prefix:"+want {
				t.Fatalf("AppendEncode len=%d:\n got %q\nwant %q", n, appended, "prefix:"+want)
			}
		}
	}
}

func TestDecodeGeneralMatchesOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for n := 0; n <= 300; n++ {
		src := make([]byte, rng.Intn(n+1))
		rng.Read(src)
		for i := range src {
			src[i] = Alphabet[int(src[i])%58]
		}
		if len(src) > 3 {
			src[0], src[1] = Alphabet[0], Alphabet[0]
		}
		s := string(src)
		got, err := Decode(s)
		want, oerr := referenceDecode(s)
		if (err != nil) != (oerr != nil) {
			t.Fatalf("Decode(%q) err=%v, oracle err=%v", s, err, oerr)
		}
		if err != nil {
			continue
		}
		if string(got) != string(want) {
			t.Fatalf("Decode(%q) = %x, want %x", s, got, want)
		}
		appended, err := AppendDecode([]byte("pfx:"), s)
		if err != nil || string(appended) != "pfx:"+string(want) {
			t.Fatalf("AppendDecode(%q) = %x (err=%v), want pfx+%x", s, appended, err, want)
		}
	}
}

func TestDecodeGeneralInvalidChar(t *testing.T) {
	for _, tc := range []struct {
		s    string
		char byte
		idx  int
	}{
		{"1O1", 'O', 1},
		{"0abc", '0', 0},
		{"abIl", 'I', 2},
		{"abcl", 'l', 3},
		{"abc\xff", 0xff, 3},
	} {
		_, err := Decode(tc.s)
		if err == nil {
			t.Fatalf("Decode(%q) = nil error, want InvalidCharacterError", tc.s)
		}
		var ice InvalidCharacterError
		if !errors.As(err, &ice) {
			t.Fatalf("Decode(%q) err=%T (%v), want InvalidCharacterError", tc.s, err, err)
		}
		if ice.Char != tc.char || ice.Index != tc.idx {
			t.Fatalf("Decode(%q) err=%+v, want Char=%q Index=%d", tc.s, ice, tc.char, tc.idx)
		}
	}
}
