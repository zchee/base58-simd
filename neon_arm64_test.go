// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

//go:build arm64 && goexperiment.simd

package base58

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/rand"
	"strings"
	"testing"
)

func TestBackendIsNEON(t *testing.T) {
	if got := Backend(); got != "neon" {
		t.Fatalf("Backend() = %q, want %q", got, "neon")
	}
}

func TestArchSIMD32Differential(t *testing.T) {
	rng := rand.New(rand.NewSource(20260401))

	check := func(t *testing.T, src [32]byte) {
		t.Helper()
		w := words32(&src)
		wantMAC := mac32Scalar(&w)
		gotMAC := mac32ArchSIMD(&w)
		if gotMAC != wantMAC {
			t.Fatalf("mac32ArchSIMD(%x) = %v, want %v", src, gotMAC, wantMAC)
		}
		wantEnc := encode32Scalar(&src)
		if got := encode32ArchSIMD(&src); got != wantEnc {
			t.Fatalf("encode32ArchSIMD(%x) = %q, want %q", src, got, wantEnc)
		}
	}

	// Edge cases: all-0x00, all-0xFF, leading 0..32 zeros with 0x01 and 0xFF tails.
	var zero [32]byte
	check(t, zero)

	var maxv [32]byte
	for i := range maxv {
		maxv[i] = 0xff
	}
	check(t, maxv)

	for z := 0; z <= 32; z++ {
		var s1, s2 [32]byte
		if z < 32 {
			s1[z] = 1
			for k := z; k < 32; k++ {
				s2[k] = 0xff
			}
		}
		check(t, s1)
		check(t, s2)
	}

	// 10,000+ random inputs including structured leading zeros and sparse words.
	for i := 0; i < 12000; i++ {
		var src [32]byte
		rng.Read(src[:])
		switch i % 6 {
		case 0:
			z := rng.Intn(33)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		case 1:
			// Sparse words (some 32-bit words zero).
			for w := 0; w < 8; w++ {
				if rng.Intn(2) == 0 {
					binary.BigEndian.PutUint32(src[4*w:], 0)
				}
			}
		}
		check(t, src)
	}
}

func TestArchSIMD64AndDecodeDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(20260406))
	for i := 0; i < 2000; i++ {
		var s32 [32]byte
		rng.Read(s32[:])
		if i%4 == 0 {
			for k := 0; k < rng.Intn(33); k++ {
				s32[k] = 0
			}
		}
		enc32 := encode32Scalar(&s32)
		if got := string(appendEncode32ArchSIMD(nil, &s32)); got != enc32 {
			t.Fatalf("appendEncode32ArchSIMD mismatch: got %q, want %q", got, enc32)
		}
		if got, err := decode32ArchSIMD(enc32); err != nil || got != s32 {
			t.Fatalf("decode32ArchSIMD(%q) = (%x, %v), want (%x, nil)", enc32, got, err, s32)
		}

		var s64 [64]byte
		rng.Read(s64[:])
		if i%4 == 0 {
			for k := 0; k < rng.Intn(65); k++ {
				s64[k] = 0
			}
		}
		enc64 := encode64Scalar(&s64)
		if got := encode64ArchSIMD(&s64); got != enc64 {
			t.Fatalf("encode64ArchSIMD mismatch: got %q, want %q", got, enc64)
		}
		if got := string(appendEncode64ArchSIMD(nil, &s64)); got != enc64 {
			t.Fatalf("appendEncode64ArchSIMD mismatch: got %q, want %q", got, enc64)
		}
		if got, err := decode64ArchSIMD(enc64); err != nil || got != s64 {
			t.Fatalf("decode64ArchSIMD(%q) = (%x, %v), want (%x, nil)", enc64, got, err, s64)
		}
	}
}

func TestNEONAsmDirectEntryPoints(t *testing.T) {
	var src32 [32]byte
	for i := range src32 {
		src32[i] = byte(i*9 + 5)
	}
	var dst32 [48]byte
	n32 := encode32NEONAsm(&dst32[0], &src32)
	want32 := encode32Scalar(&src32)
	if string(dst32[:n32]) != want32 {
		t.Fatalf("encode32NEONAsm = %q, want %q", dst32[:n32], want32)
	}
	var out32 [32]byte
	if rc := decode32NEONAsm(&out32, want32); rc != 0 || out32 != src32 {
		t.Fatalf("decode32NEONAsm = (%x, rc=%d), want (%x, 0)", out32, rc, src32)
	}

	var src64 [64]byte
	for i := range src64 {
		src64[i] = byte(i*11 + 3)
	}
	var dst64 [96]byte
	n64 := encode64NEONAsm(&dst64[0], &src64)
	want64 := encode64Scalar(&src64)
	if string(dst64[:n64]) != want64 {
		t.Fatalf("encode64NEONAsm = %q, want %q", dst64[:n64], want64)
	}
	var out64 [64]byte
	if rc := decode64NEONAsm(&out64, want64); rc != 0 || out64 != src64 {
		t.Fatalf("decode64NEONAsm = (%x, rc=%d), want (%x, 0)", out64, rc, src64)
	}
}

func BenchmarkCompareBackends(b *testing.B) {
	buf := make([]byte, 0, 128)
	b.Run("AppendEncode32/Scalar", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSinkB = appendEncode32Scalar(buf[:0], &benchSrc32)
		}
	})
	b.Run("AppendEncode32/ArchSIMD", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSinkB = appendEncode32ArchSIMD(buf[:0], &benchSrc32)
		}
	})
	b.Run("AppendEncode32/NEON", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSinkB = appendEncode32NEON(buf[:0], &benchSrc32)
		}
	})
	b.Run("Decode32/Scalar", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSink32, _ = decode32Scalar(benchStr32)
		}
	})
	b.Run("Decode32/ArchSIMD", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSink32, _ = decode32ArchSIMD(benchStr32)
		}
	})
	b.Run("Decode32/NEON", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSink32, _ = decode32NEON(benchStr32)
		}
	})
	b.Run("AppendEncode64/Scalar", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSinkB = appendEncode64Scalar(buf[:0], &benchSrc64)
		}
	})
	b.Run("AppendEncode64/ArchSIMD", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSinkB = appendEncode64ArchSIMD(buf[:0], &benchSrc64)
		}
	})
	b.Run("AppendEncode64/NEON", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSinkB = appendEncode64NEON(buf[:0], &benchSrc64)
		}
	})
	b.Run("Decode64/Scalar", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSink64, _ = decode64Scalar(benchStr64)
		}
	})
	b.Run("Decode64/ArchSIMD", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSink64, _ = decode64ArchSIMD(benchStr64)
		}
	})
	b.Run("Decode64/NEON", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			benchSink64, _ = decode64NEON(benchStr64)
		}
	})
}

func TestNEON32EncodeDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(20260402))

	sentinelBuf := make([]byte, 128)
	check := func(t *testing.T, src [32]byte) {
		t.Helper()
		want := encode32Scalar(&src)
		if got := encode32NEON(&src); got != want {
			t.Fatalf("encode32NEON(%x) = %q, want %q", src, got, want)
		}
		if got := Encode32(&src); got != want {
			t.Fatalf("Encode32(%x) = %q, want %q", src, got, want)
		}
		if got := Encode(src[:]); got != want {
			t.Fatalf("Encode(32B %x) = %q, want %q", src, got, want)
		}

		// Append with nil/tight capacity (forces allocation path).
		if got := string(appendEncode32NEON(nil, &src)); got != want {
			t.Fatalf("appendEncode32NEON(nil, %x) = %q, want %q", src, got, want)
		}
		tight := []byte("pfx:")
		tight = tight[:len(tight):len(tight)]
		if got := string(appendEncode32NEON(tight, &src)); got != "pfx:"+want {
			t.Fatalf("appendEncode32NEON(tight, %x) = %q, want %q", src, got, "pfx:"+want)
		}

		// Append with ample capacity + verify sentinel bytes past len(out) are untouched.
		for i := range sentinelBuf {
			sentinelBuf[i] = 0xA5
		}
		copy(sentinelBuf[:5], "head:")
		out := appendEncode32NEON(sentinelBuf[:5], &src)
		if string(out) != "head:"+want {
			t.Fatalf("appendEncode32NEON(prealloc, %x) = %q, want %q", src, out, "head:"+want)
		}
		for idx := len(out); idx < len(sentinelBuf); idx++ {
			if sentinelBuf[idx] != 0xA5 {
				t.Fatalf("appendEncode32NEON overwrote spare capacity at %d (len=%d): got 0x%02x", idx, len(out), sentinelBuf[idx])
			}
		}
	}

	var zero [32]byte
	check(t, zero)

	var maxv [32]byte
	for i := range maxv {
		maxv[i] = 0xff
	}
	check(t, maxv)

	for z := 0; z <= 32; z++ {
		var s1, s2, s3 [32]byte
		if z < 32 {
			s1[z] = 0x01
			s2[z] = 0x80
			for k := z; k < 32; k++ {
				s3[k] = 0xff
			}
		}
		check(t, s1)
		check(t, s2)
		check(t, s3)
	}

	// Single-bit and limb-boundary patterns.
	for bit := 0; bit < 256; bit++ {
		var s [32]byte
		s[bit/8] = 1 << (7 - (bit % 8))
		check(t, s)
	}

	for i := 0; i < 12000; i++ {
		var src [32]byte
		rng.Read(src[:])
		if i%4 == 0 {
			z := rng.Intn(33)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		}
		check(t, src)
	}
}

func TestNEON64EncodeDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(20260403))

	sentinelBuf := make([]byte, 192)
	check := func(t *testing.T, src [64]byte) {
		t.Helper()
		want := encode64Scalar(&src)
		if got := encode64NEON(&src); got != want {
			t.Fatalf("encode64NEON(%x) = %q, want %q", src, got, want)
		}
		if got := Encode64(&src); got != want {
			t.Fatalf("Encode64(%x) = %q, want %q", src, got, want)
		}
		if got := Encode(src[:]); got != want {
			t.Fatalf("Encode(64B %x) = %q, want %q", src, got, want)
		}

		if got := string(appendEncode64NEON(nil, &src)); got != want {
			t.Fatalf("appendEncode64NEON(nil, %x) = %q, want %q", src, got, want)
		}
		tight := []byte("pfx:")
		tight = tight[:len(tight):len(tight)]
		if got := string(appendEncode64NEON(tight, &src)); got != "pfx:"+want {
			t.Fatalf("appendEncode64NEON(tight, %x) = %q, want %q", src, got, "pfx:"+want)
		}

		for i := range sentinelBuf {
			sentinelBuf[i] = 0x5A
		}
		copy(sentinelBuf[:5], "head:")
		out := appendEncode64NEON(sentinelBuf[:5], &src)
		if string(out) != "head:"+want {
			t.Fatalf("appendEncode64NEON(prealloc, %x) = %q, want %q", src, out, "head:"+want)
		}
		for idx := len(out); idx < len(sentinelBuf); idx++ {
			if sentinelBuf[idx] != 0x5A {
				t.Fatalf("appendEncode64NEON overwrote spare capacity at %d (len=%d): got 0x%02x", idx, len(out), sentinelBuf[idx])
			}
		}
	}

	var zero [64]byte
	check(t, zero)

	var maxv [64]byte
	for i := range maxv {
		maxv[i] = 0xff
	}
	check(t, maxv)

	for z := 0; z <= 64; z++ {
		var s1, s2, s3 [64]byte
		if z < 64 {
			s1[z] = 0x01
			s2[z] = 0x80
			for k := z; k < 64; k++ {
				s3[k] = 0xff
			}
		}
		check(t, s1)
		check(t, s2)
		check(t, s3)
	}

	for bit := 0; bit < 512; bit++ {
		var s [64]byte
		s[bit/8] = 1 << (7 - (bit % 8))
		check(t, s)
	}

	for i := 0; i < 12000; i++ {
		var src [64]byte
		rng.Read(src[:])
		if i%4 == 0 {
			z := rng.Intn(65)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		}
		check(t, src)
	}
}

func TestNEON32DecodeDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(20260404))

	assertMatchScalar := func(t *testing.T, s string) {
		t.Helper()
		want, wantErr := decode32Scalar(s)
		got, gotErr := decode32NEON(s)
		if (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("decode32NEON(%q) err = %v, want %v", s, gotErr, wantErr)
		}
		if wantErr != nil {
			if gotErr != wantErr {
				t.Fatalf("decode32NEON(%q) exact err = %#v, want %#v", s, gotErr, wantErr)
			}
			return
		}
		if got != want {
			t.Fatalf("decode32NEON(%q) = %x, want %x", s, got, want)
		}
	}

	// All-zero, all-0xFF, and leading-zero inputs 0..32.
	var zero [32]byte
	assertMatchScalar(t, encode32Scalar(&zero))

	var maxv [32]byte
	for i := range maxv {
		maxv[i] = 0xff
	}
	maxStr := encode32Scalar(&maxv)
	assertMatchScalar(t, maxStr)

	// Exact max+1 overflow (increment last base58 digit of maxStr).
	maxPlus1 := []byte(maxStr)
	lastIdx := strings.IndexByte(Alphabet, maxPlus1[len(maxPlus1)-1])
	maxPlus1[len(maxPlus1)-1] = Alphabet[lastIdx+1]
	assertMatchScalar(t, string(maxPlus1))
	if _, err := decode32NEON(string(maxPlus1)); !errors.Is(err, ErrOverflow) {
		t.Fatalf("decode32NEON(max+1) err = %v, want ErrOverflow", err)
	}

	for z := 0; z <= 32; z++ {
		var s1, s2 [32]byte
		if z < 32 {
			s1[z] = 1
			for k := z; k < 32; k++ {
				s2[k] = 0xff
			}
		}
		assertMatchScalar(t, encode32Scalar(&s1))
		assertMatchScalar(t, encode32Scalar(&s2))
	}

	// Required overflow / length / non-canonical edge cases.
	edgeStrings := []string{
		"",
		strings.Repeat("1", 31),
		strings.Repeat("1", 32),
		strings.Repeat("1", 33),
		strings.Repeat("z", 44),
		strings.Repeat("z", 45),
		"1" + strings.Repeat("z", 43),
		strings.Repeat("1", 10) + strings.Repeat("z", 34),
		strings.Repeat("2", 32),
		strings.Repeat("2", 43),
		strings.Repeat("1", 31) + "2",
	}
	for _, s := range edgeStrings {
		assertMatchScalar(t, s)
	}

	// InvalidCharacterError at EVERY position 0..43 across all valid lengths 32..44,
	// including ASCII lookalikes ('0', 'O', 'I', 'l'), control/punctuation, and high-bit bytes >= 0x80.
	badBytes := []byte{
		0x00, 0x1f, 0x20, '0', ':', '@', 'I', 'O', '[', '`', 'l', '{', 0x7f,
		0x80, 0x81, 0x31 | 0x80, 0x41 | 0x80, 0x7a | 0x80, 0xfe, 0xff,
	}
	for length := MinEncodedLen32; length <= MaxEncodedLen32; length++ {
		base := bytes.Repeat([]byte{'2'}, length)
		for pos := 0; pos < length; pos++ {
			for _, bad := range badBytes {
				buf := append([]byte(nil), base...)
				buf[pos] = bad
				// Also place a second invalid byte later to verify FIRST-index reporting.
				if pos+1 < length {
					buf[length-1] = 0xff
				}
				s := string(buf)
				assertMatchScalar(t, s)
				_, err := decode32NEON(s)
				wantICE := InvalidCharacterError{Char: bad, Index: pos}
				if err != wantICE {
					t.Fatalf("len=%d pos=%d bad=0x%02x: got err=%#v, want %#v", length, pos, bad, err, wantICE)
				}
			}
		}
	}

	// Exhaustive test over ALL 256 byte values at start, middle, and end of a 44-byte string.
	for b := 0; b < 256; b++ {
		if decodeTable[b] >= 0 {
			continue
		}
		for _, pos := range []int{0, 11, 15, 16, 27, 28, 31, 32, 43} {
			buf := []byte(maxStr)
			buf[pos] = byte(b)
			assertMatchScalar(t, string(buf))
		}
	}

	// 10,000+ random 32-byte round-trips + 5,000 random base58 strings of varying lengths.
	for i := 0; i < 10000; i++ {
		var src [32]byte
		rng.Read(src[:])
		if i%4 == 0 {
			z := rng.Intn(33)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		}
		s := encode32Scalar(&src)
		assertMatchScalar(t, s)
	}
	for i := 0; i < 5000; i++ {
		L := 28 + rng.Intn(20)
		b := make([]byte, L)
		for j := range b {
			b[j] = Alphabet[rng.Intn(58)]
		}
		if i%4 == 0 && L > 0 {
			z := rng.Intn(L)
			for j := 0; j < z; j++ {
				b[j] = '1'
			}
		}
		assertMatchScalar(t, string(b))
	}
}

func TestNEON64DecodeDifferential(t *testing.T) {
	rng := rand.New(rand.NewSource(20260405))

	assertMatchScalar := func(t *testing.T, s string) {
		t.Helper()
		want, wantErr := decode64Scalar(s)
		got, gotErr := decode64NEON(s)
		if (gotErr == nil) != (wantErr == nil) {
			t.Fatalf("decode64NEON(%q) err = %v, want %v", s, gotErr, wantErr)
		}
		if wantErr != nil {
			if gotErr != wantErr {
				t.Fatalf("decode64NEON(%q) exact err = %#v, want %#v", s, gotErr, wantErr)
			}
			return
		}
		if got != want {
			t.Fatalf("decode64NEON(%q) = %x, want %x", s, got, want)
		}
	}

	var zero [64]byte
	assertMatchScalar(t, encode64Scalar(&zero))

	var maxv [64]byte
	for i := range maxv {
		maxv[i] = 0xff
	}
	maxStr := encode64Scalar(&maxv)
	assertMatchScalar(t, maxStr)

	maxPlus1 := []byte(maxStr)
	lastIdx := strings.IndexByte(Alphabet, maxPlus1[len(maxPlus1)-1])
	maxPlus1[len(maxPlus1)-1] = Alphabet[lastIdx+1]
	assertMatchScalar(t, string(maxPlus1))
	if _, err := decode64NEON(string(maxPlus1)); !errors.Is(err, ErrOverflow) {
		t.Fatalf("decode64NEON(max+1) err = %v, want ErrOverflow", err)
	}

	for z := 0; z <= 64; z++ {
		var s1, s2 [64]byte
		if z < 64 {
			s1[z] = 1
			for k := z; k < 64; k++ {
				s2[k] = 0xff
			}
		}
		assertMatchScalar(t, encode64Scalar(&s1))
		assertMatchScalar(t, encode64Scalar(&s2))
	}

	edgeStrings := []string{
		"",
		strings.Repeat("1", 63),
		strings.Repeat("1", 64),
		strings.Repeat("1", 65),
		strings.Repeat("z", 88),
		strings.Repeat("z", 89),
		"1" + strings.Repeat("z", 87),
		strings.Repeat("1", 20) + strings.Repeat("z", 68),
		strings.Repeat("2", 64),
		strings.Repeat("2", 87),
		strings.Repeat("1", 63) + "2",
	}
	for _, s := range edgeStrings {
		assertMatchScalar(t, s)
	}

	// InvalidCharacterError at EVERY position 0..87 across lengths 64..88, including high-bit bytes >= 0x80.
	badBytes := []byte{
		0x00, 0x20, '0', ':', 'I', 'O', '[', 'l', '{', 0x7f,
		0x80, 0x81, 0x31 | 0x80, 0x7a | 0x80, 0xff,
	}
	for length := MinEncodedLen64; length <= MaxEncodedLen64; length++ {
		base := bytes.Repeat([]byte{'2'}, length)
		for pos := 0; pos < length; pos++ {
			for _, bad := range badBytes {
				buf := append([]byte(nil), base...)
				buf[pos] = bad
				if pos+1 < length {
					buf[length-1] = 0x80
				}
				s := string(buf)
				assertMatchScalar(t, s)
				_, err := decode64NEON(s)
				wantICE := InvalidCharacterError{Char: bad, Index: pos}
				if err != wantICE {
					t.Fatalf("len=%d pos=%d bad=0x%02x: got err=%#v, want %#v", length, pos, bad, err, wantICE)
				}
			}
		}
	}

	for b := 0; b < 256; b++ {
		if decodeTable[b] >= 0 {
			continue
		}
		for _, pos := range []int{0, 15, 16, 31, 32, 47, 48, 63, 64, 79, 80, 87} {
			buf := []byte(maxStr)
			buf[pos] = byte(b)
			assertMatchScalar(t, string(buf))
		}
	}

	for i := 0; i < 10000; i++ {
		var src [64]byte
		rng.Read(src[:])
		if i%4 == 0 {
			z := rng.Intn(65)
			for k := 0; k < z; k++ {
				src[k] = 0
			}
		}
		s := encode64Scalar(&src)
		assertMatchScalar(t, s)
	}
	for i := 0; i < 5000; i++ {
		L := 60 + rng.Intn(32)
		b := make([]byte, L)
		for j := range b {
			b[j] = Alphabet[rng.Intn(58)]
		}
		if i%4 == 0 && L > 0 {
			z := rng.Intn(L)
			for j := 0; j < z; j++ {
				b[j] = '1'
			}
		}
		assertMatchScalar(t, string(b))
	}
}
