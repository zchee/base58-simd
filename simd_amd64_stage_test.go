// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

//go:build amd64 && goexperiment.simd

package base58

import (
	"math/rand"
	"testing"
	"unsafe"
)

// TestAMD64Stages checks each assembly stage against its scalar counterpart so
// that failures point at a single stage.
func TestAMD64Stages(t *testing.T) {
	rng := rand.New(rand.NewSource(4242))
	for i := 0; i < 20000; i++ {
		var src [32]byte
		rng.Read(src[:])
		if i%7 == 0 {
			for k := 0; k < rng.Intn(33); k++ {
				src[k] = 0
			}
		}
		var gotI, wantI [9]uint64
		w := words32(&src)
		wantI = mac32Scalar(&w)
		before := src
		wantZeros := countLeadingZeroBytes32(&src)
		gotZeros := encode32MACAVX512(&gotI, &src)
		if before != src {
			t.Fatalf("src modified by MAC: before %x after %x", before, src)
		}
		if gotZeros != wantZeros {
			t.Fatalf("inZeros(%x) = %d, want %d", src, gotZeros, wantZeros)
		}
		if gotI != wantI {
			t.Fatalf("mac32(%x) = %v, want %v", src, gotI, wantI)
		}
	}
	t.Log("mac32AVX512 OK")

	for i := 0; i < 20000; i++ {
		var src [32]byte
		rng.Read(src[:])
		if i%5 == 0 {
			for k := 0; k < rng.Intn(33); k++ {
				src[k] = 0
			}
		}
		want := encode32Scalar(&src)
		var buf [MaxEncodedLen32]byte
		n := encode32KernelAVX512(&buf[0], &src)
		if got := string(buf[:n]); got != want {
			t.Fatalf("encode32(%x) = %q, want %q", src, got, want)
		}
	}
	t.Log("encode32AVX512 OK")

	for i := 0; i < 20000; i++ {
		L := MinEncodedLen32 + rng.Intn(MaxEncodedLen32-MinEncodedLen32+1)
		b := make([]byte, L)
		for j := range b {
			b[j] = Alphabet[rng.Intn(58)]
		}
		if i%4 == 0 {
			for k := 0; k < rng.Intn(L+1); k++ {
				b[k] = '1'
			}
		}
		s := string(b)
		wantOut, wantErr := decode32Scalar(s)
		gotOut, gotErr := decode32AVX512(s)
		if gotErr != wantErr || gotOut != wantOut {
			var d [64]byte
			rc, zeros := decode32VALIDAVX512(&d, unsafe.StringData(s), len(s))
			var o2 [32]byte
			prc := decode32PACKAVX512(&o2, &d, zeros)
			t.Fatalf("decode32(%q len=%d) valid rc=%#x zeros=%d pack rc=%d digits=% x\n got (%x, %v), want (%x, %v)", s, len(s), rc, zeros, prc, d[:45], gotOut, gotErr, wantOut, wantErr)
		}
	}
	t.Log("decode32AVX512 OK")

	var max32 [32]byte
	for i := range max32 {
		max32[i] = 0xff
	}
	s44 := encode32Scalar(&max32)
	for idx := 0; idx < 44; idx++ {
		for _, ch := range []byte{0x00, '0', 'O', 'I', 'l', 0x80, 0xff, '/'} {
			b := []byte(s44)
			b[idx] = ch
			wantOut, wantErr := decode32Scalar(string(b))
			gotOut, gotErr := decode32AVX512(string(b))
			if gotErr != wantErr || gotOut != wantOut {
				t.Fatalf("decode32 idx=%d ch=%#x: got (%x,%v) want (%x,%v)", idx, ch, gotOut, gotErr, wantOut, wantErr)
			}
		}
	}
	t.Log("decode32AVX512 invalid chars OK")

	for i := 0; i < 20000; i++ {
		var src [64]byte
		rng.Read(src[:])
		if i%5 == 0 {
			for k := 0; k < rng.Intn(65); k++ {
				src[k] = 0
			}
		}
		want := encode64Scalar(&src)
		var buf [MaxEncodedLen64]byte
		n := encode64KernelAVX512(&buf[0], &src)
		if got := string(buf[:n]); got != want {
			t.Fatalf("encode64(%x) = %q, want %q", src, got, want)
		}
	}
	t.Log("encode64AVX512 OK")

	for i := 0; i < 20000; i++ {
		L := MinEncodedLen64 + rng.Intn(MaxEncodedLen64-MinEncodedLen64+1)
		b := make([]byte, L)
		for j := range b {
			b[j] = Alphabet[rng.Intn(58)]
		}
		if i%4 == 0 {
			for k := 0; k < rng.Intn(L+1); k++ {
				b[k] = '1'
			}
		}
		s := string(b)
		wantOut, wantErr := decode64Scalar(s)
		gotOut, gotErr := decode64AVX512(s)
		if gotErr != wantErr || gotOut != wantOut {
			var d [128]byte
			rc, zeros := decode64VALIDAVX512(&d, unsafe.StringData(s), len(s))
			t.Fatalf("decode64(%q len=%d) valid rc=%#x zeros=%d\n got (%x, %v), want (%x, %v)", s, len(s), rc, zeros, gotOut, gotErr, wantOut, wantErr)
		}
	}
	t.Log("decode64AVX512 OK")
}
