// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import (
	"errors"
	"math/rand"
	"strings"
	"testing"
)

func TestEncode32ScalarMatchesGeneral(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	for i := 0; i < 3000; i++ {
		var src [32]byte
		rng.Read(src[:])
		if i%4 == 0 {
			z := rng.Intn(33)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		}
		want := referenceEncode(src[:])
		if got := encode32Scalar(&src); got != want {
			t.Fatalf("encode32Scalar mismatch for %x:\n got %q\nwant %q", src, got, want)
		}
		if got := Encode32(&src); got != want {
			t.Fatalf("Encode32 mismatch for %x:\n got %q\nwant %q", src, got, want)
		}
		if got := string(AppendEncode32([]byte("p:"), &src)); got != "p:"+want {
			t.Fatalf("AppendEncode32 mismatch for %x:\n got %q\nwant %q", src, got, "p:"+want)
		}
	}
	var z [32]byte
	if got := Encode32(&z); got != strings.Repeat("1", 32) {
		t.Fatalf("all-zero Encode32 = %q", got)
	}
}

func TestEncode64ScalarMatchesGeneral(t *testing.T) {
	rng := rand.New(rand.NewSource(30))
	for i := 0; i < 3000; i++ {
		var src [64]byte
		rng.Read(src[:])
		if i%4 == 0 {
			z := rng.Intn(65)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		}
		want := referenceEncode(src[:])
		if got := encode64Scalar(&src); got != want {
			t.Fatalf("encode64Scalar mismatch for %x:\n got %q\nwant %q", src, got, want)
		}
		if got := Encode64(&src); got != want {
			t.Fatalf("Encode64 mismatch for %x:\n got %q\nwant %q", src, got, want)
		}
		if got := string(AppendEncode64([]byte("p:"), &src)); got != "p:"+want {
			t.Fatalf("AppendEncode64 mismatch for %x:\n got %q\nwant %q", src, got, "p:"+want)
		}
	}
	var z [64]byte
	if got := Encode64(&z); got != strings.Repeat("1", 64) {
		t.Fatalf("all-zero Encode64 = %q", got)
	}
	var maxv [64]byte
	for i := range maxv {
		maxv[i] = 0xff
	}
	if got, want := Encode64(&maxv), referenceEncode(maxv[:]); got != want {
		t.Fatalf("all-0xff Encode64:\n got %q\nwant %q", got, want)
	}
}

func TestDecode32ScalarRoundTripAndDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(4))
	for i := 0; i < 3000; i++ {
		var src [32]byte
		rng.Read(src[:])
		if i%4 == 0 {
			z := rng.Intn(33)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		}
		s := referenceEncode(src[:])
		got, err := decode32Scalar(s)
		if err != nil {
			t.Fatalf("decode32Scalar(%q): %v", s, err)
		}
		if got != src {
			t.Fatalf("decode32Scalar(%q) = %x, want %x", s, got, src)
		}
		gotPub, err := Decode32(s)
		if err != nil || gotPub != src {
			t.Fatalf("Decode32(%q) = %x, err=%v", s, gotPub, err)
		}
	}
	// Random base58 strings of varying lengths: must match (len(ref)==32).
	for i := 0; i < 2000; i++ {
		L := 28 + rng.Intn(20)
		b := make([]byte, L)
		for j := range b {
			b[j] = Alphabet[rng.Intn(58)]
		}
		if i%5 == 0 && L > 0 {
			z := rng.Intn(L)
			for j := 0; j < z; j++ {
				b[j] = '1'
			}
		}
		s := string(b)
		ref, rerr := referenceDecode(s)
		got, err := Decode32(s)
		wantOK := rerr == nil && len(ref) == 32
		if wantOK {
			if err != nil || string(got[:]) != string(ref) {
				t.Fatalf("Decode32(%q) = (%x, %v), want (%x, nil)", s, got, err, ref)
			}
		} else if err == nil {
			t.Fatalf("Decode32(%q) succeeded (%x), but oracle decoded %d bytes (err=%v)", s, got, len(ref), rerr)
		}
	}
}

func TestDecode64ScalarRoundTripAndDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(40))
	for i := 0; i < 3000; i++ {
		var src [64]byte
		rng.Read(src[:])
		if i%4 == 0 {
			z := rng.Intn(65)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		}
		s := referenceEncode(src[:])
		got, err := decode64Scalar(s)
		if err != nil {
			t.Fatalf("decode64Scalar(%q): %v", s, err)
		}
		if got != src {
			t.Fatalf("decode64Scalar(%q) = %x, want %x", s, got, src)
		}
		gotPub, err := Decode64(s)
		if err != nil || gotPub != src {
			t.Fatalf("Decode64(%q) = %x, err=%v", s, gotPub, err)
		}
	}
	for i := 0; i < 2000; i++ {
		L := 60 + rng.Intn(32)
		b := make([]byte, L)
		for j := range b {
			b[j] = Alphabet[rng.Intn(58)]
		}
		if i%5 == 0 && L > 0 {
			z := rng.Intn(L)
			for j := 0; j < z; j++ {
				b[j] = '1'
			}
		}
		s := string(b)
		ref, rerr := referenceDecode(s)
		got, err := Decode64(s)
		wantOK := rerr == nil && len(ref) == 64
		if wantOK {
			if err != nil || string(got[:]) != string(ref) {
				t.Fatalf("Decode64(%q) = (%x, %v), want (%x, nil)", s, got, err, ref)
			}
		} else if err == nil {
			t.Fatalf("Decode64(%q) succeeded (%x), but oracle decoded %d bytes (err=%v)", s, got, len(ref), rerr)
		}
	}
}

func TestDecodeFixedRejections(t *testing.T) {
	bad32 := []string{
		"",
		strings.Repeat("1", 31),
		strings.Repeat("z", 45),
		strings.Repeat("z", 44),             // > 2^256 - 1
		strings.Repeat("1", 33),             // 33 zero bytes
		"1" + strings.Repeat("z", 43),       // 1 zero byte + > 2^248 - 1
		strings.Repeat("2", 32),             // decodes to 23 bytes, not 32!
		strings.Repeat("1", 31) + "O",       // invalid char at index 31
		strings.Repeat("1", 32) + "O",       // invalid char at index 32
	}
	for _, c := range bad32 {
		if _, err := Decode32(c); err == nil {
			t.Errorf("Decode32(%q) accepted, want error", c)
		}
	}
	var ice InvalidCharacterError
	if _, err := Decode32(strings.Repeat("1", 31) + "O"); !errors.As(err, &ice) || ice.Char != 'O' || ice.Index != 31 {
		t.Errorf("Decode32 invalid char err = %v, want InvalidCharacterError{O, 31}", err)
	}

	var max32 [32]byte
	for i := range max32 {
		max32[i] = 0xff
	}
	s32 := Encode32(&max32)
	if len(s32) != 44 {
		t.Fatalf("max32 encoded len = %d, want 44", len(s32))
	}
	if got, err := Decode32(s32); err != nil || got != max32 {
		t.Fatalf("Decode32(max32) = (%x, %v)", got, err)
	}

	bad64 := []string{
		"",
		strings.Repeat("1", 63),
		strings.Repeat("z", 89),
		strings.Repeat("z", 88),
		strings.Repeat("1", 65),
		"1" + strings.Repeat("z", 87),
		strings.Repeat("2", 64),
		strings.Repeat("1", 63) + "0",
	}
	for _, c := range bad64 {
		if _, err := Decode64(c); err == nil {
			t.Errorf("Decode64(%q) accepted, want error", c)
		}
	}
	var max64 [64]byte
	for i := range max64 {
		max64[i] = 0xff
	}
	s64 := Encode64(&max64)
	if len(s64) != 88 {
		t.Fatalf("max64 encoded len = %d, want 88", len(s64))
	}
	if got, err := Decode64(s64); err != nil || got != max64 {
		t.Fatalf("Decode64(max64) = (%x, %v)", got, err)
	}
}
