// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

//go:build amd64 && goexperiment.simd

package base58

import (
	"bytes"
	"errors"
	"math/rand"
	"simd/archsimd"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

type fixedCodec struct {
	name           string
	available      bool
	encode32       func(*[32]byte) string
	appendEncode32 func([]byte, *[32]byte) []byte
	encode64       func(*[64]byte) string
	appendEncode64 func([]byte, *[64]byte) []byte
	decode32       func(string) ([32]byte, error)
	decode64       func(string) ([64]byte, error)
}

func amd64Codecs() []fixedCodec {
	return []fixedCodec{
		{
			name:           "avx2",
			available:      archsimd.X86.AVX2(),
			encode32:       encode32AVX2,
			appendEncode32: appendEncode32AVX2,
			encode64:       encode64AVX2,
			appendEncode64: appendEncode64AVX2,
			decode32:       decode32AVX2,
			decode64:       decode64AVX2,
		},
		{
			name:           "avx512",
			available:      archsimd.X86.AVX512() && archsimd.X86.AVX512VBMI(),
			encode32:       encode32AVX512,
			appendEncode32: appendEncode32AVX512,
			encode64:       encode64AVX512,
			appendEncode64: appendEncode64AVX512,
			decode32:       decode32AVX512,
			decode64:       decode64AVX512,
		},
	}
}

func TestAMD64BackendSelection(t *testing.T) {
	got := Backend()
	switch {
	case archsimd.X86.AVX512() && archsimd.X86.AVX512VBMI():
		if got != "avx512" {
			t.Fatalf("Backend() = %q, want \"avx512\"", got)
		}
	case archsimd.X86.AVX2():
		if got != "avx2" {
			t.Fatalf("Backend() = %q, want \"avx2\"", got)
		}
	default:
		if got != "scalar" {
			t.Fatalf("Backend() = %q, want \"scalar\"", got)
		}
	}
}

func TestAMD64EncodeDecode32Differential(t *testing.T) {
	for _, tc := range amd64Codecs() {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.available {
				t.Skipf("%s not supported on this CPU", tc.name)
			}

			var edgeCases [][32]byte
			// All-zero and all-0xFF.
			var zeros, ones [32]byte
			for i := range ones {
				ones[i] = 0xff
			}
			edgeCases = append(edgeCases, zeros, ones)

			// Leading zeros 0..32 with minimal (0x01), maximal (0xff), and random suffixes.
			rng := rand.New(rand.NewSource(20261211))
			for z := 0; z <= 32; z++ {
				var minV, maxV, rndV [32]byte
				if z < 32 {
					minV[z] = 1
					for k := z; k < 32; k++ {
						maxV[k] = 0xff
					}
					rng.Read(rndV[z:])
					if rndV[z] == 0 {
						rndV[z] = 1
					}
				}
				edgeCases = append(edgeCases, minV, maxV, rndV)
			}

			// Single-bit patterns across all 256 bits.
			for bit := 0; bit < 256; bit++ {
				var v [32]byte
				v[bit/8] = 1 << (7 - (bit % 8))
				edgeCases = append(edgeCases, v)
			}

			check32 := func(src [32]byte) {
				want := encode32Scalar(&src)
				if got := tc.encode32(&src); got != want {
					t.Fatalf("encode32(%x) = %q, want %q", src, got, want)
				}
				prefix := []byte("hdr:")
				gotAppend := tc.appendEncode32(append([]byte(nil), prefix...), &src)
				wantAppend := appendEncode32Scalar(append([]byte(nil), prefix...), &src)
				if !bytes.Equal(gotAppend, wantAppend) {
					t.Fatalf("appendEncode32(%x) = %q, want %q", src, gotAppend, wantAppend)
				}
				dec, err := tc.decode32(want)
				if err != nil {
					t.Fatalf("decode32(%q) unexpected error: %v", want, err)
				}
				if dec != src {
					t.Fatalf("decode32(%q) = %x, want %x", want, dec, src)
				}
			}

			for _, src := range edgeCases {
				check32(src)
			}

			// 12,000+ random 32-byte inputs.
			for i := 0; i < 12000; i++ {
				var src [32]byte
				rng.Read(src[:])
				if i%5 == 0 {
					z := rng.Intn(33)
					for k := 0; k < z; k++ {
						src[k] = 0
					}
				}
				check32(src)
			}

			// Random valid-alphabet strings of lengths 28..48 compared against decode32Scalar.
			for i := 0; i < 4000; i++ {
				L := 28 + rng.Intn(21)
				buf := make([]byte, L)
				for j := range buf {
					buf[j] = Alphabet[rng.Intn(58)]
				}
				if i%4 == 0 && L > 0 {
					z := rng.Intn(L + 1)
					for j := 0; j < z; j++ {
						buf[j] = '1'
					}
				}
				s := string(buf)
				wantOut, wantErr := decode32Scalar(s)
				gotOut, gotErr := tc.decode32(s)
				if gotErr != wantErr || gotOut != wantOut {
					t.Fatalf("decode32(%q) = (%x, %v), want (%x, %v)", s, gotOut, gotErr, wantOut, wantErr)
				}
			}
		})
	}
}

func TestAMD64EncodeDecode64Differential(t *testing.T) {
	for _, tc := range amd64Codecs() {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.available {
				t.Skipf("%s not supported on this CPU", tc.name)
			}

			var edgeCases [][64]byte
			var zeros, ones [64]byte
			for i := range ones {
				ones[i] = 0xff
			}
			edgeCases = append(edgeCases, zeros, ones)

			rng := rand.New(rand.NewSource(20261212))
			for z := 0; z <= 64; z++ {
				var minV, maxV, rndV [64]byte
				if z < 64 {
					minV[z] = 1
					for k := z; k < 64; k++ {
						maxV[k] = 0xff
					}
					rng.Read(rndV[z:])
					if rndV[z] == 0 {
						rndV[z] = 1
					}
				}
				edgeCases = append(edgeCases, minV, maxV, rndV)
			}

			for bit := 0; bit < 512; bit++ {
				var v [64]byte
				v[bit/8] = 1 << (7 - (bit % 8))
				edgeCases = append(edgeCases, v)
			}

			check64 := func(src [64]byte) {
				want := encode64Scalar(&src)
				if got := tc.encode64(&src); got != want {
					t.Fatalf("encode64(%x) = %q, want %q", src, got, want)
				}
				prefix := []byte("hdr:")
				gotAppend := tc.appendEncode64(append([]byte(nil), prefix...), &src)
				wantAppend := appendEncode64Scalar(append([]byte(nil), prefix...), &src)
				if !bytes.Equal(gotAppend, wantAppend) {
					t.Fatalf("appendEncode64(%x) = %q, want %q", src, gotAppend, wantAppend)
				}
				dec, err := tc.decode64(want)
				if err != nil {
					t.Fatalf("decode64(%q) unexpected error: %v", want, err)
				}
				if dec != src {
					t.Fatalf("decode64(%q) = %x, want %x", want, dec, src)
				}
			}

			for _, src := range edgeCases {
				check64(src)
			}

			// 12,000+ random 64-byte inputs.
			for i := 0; i < 12000; i++ {
				var src [64]byte
				rng.Read(src[:])
				if i%5 == 0 {
					z := rng.Intn(65)
					for k := 0; k < z; k++ {
						src[k] = 0
					}
				}
				check64(src)
			}

			// Random valid-alphabet strings of lengths 60..92 compared against decode64Scalar.
			for i := 0; i < 4000; i++ {
				L := 60 + rng.Intn(33)
				buf := make([]byte, L)
				for j := range buf {
					buf[j] = Alphabet[rng.Intn(58)]
				}
				if i%4 == 0 && L > 0 {
					z := rng.Intn(L + 1)
					for j := 0; j < z; j++ {
						buf[j] = '1'
					}
				}
				s := string(buf)
				wantOut, wantErr := decode64Scalar(s)
				gotOut, gotErr := tc.decode64(s)
				if gotErr != wantErr || gotOut != wantOut {
					t.Fatalf("decode64(%q) = (%x, %v), want (%x, %v)", s, gotOut, gotErr, wantOut, wantErr)
				}
			}
		})
	}
}

func TestAMD64DecodeOverflowAndRejections(t *testing.T) {
	var max32 [32]byte
	for i := range max32 {
		max32[i] = 0xff
	}
	max32Str := encode32Scalar(&max32) // 44 chars, "JEKNVnkbo3jma5nREBBJCDoXFVeKkD56V3xKrvRmWxFG"
	max32Plus1 := max32Str[:43] + "H"  // exact 2^256

	var max64 [64]byte
	for i := range max64 {
		max64[i] = 0xff
	}
	max64Str := encode64Scalar(&max64) // 88 chars
	max64LastIdx := strings.IndexByte(Alphabet, max64Str[87])
	max64Plus1 := max64Str[:87] + string(Alphabet[max64LastIdx+1]) // exact 2^512

	bad32 := []string{
		"",
		strings.Repeat("1", 31),
		strings.Repeat("1", 33),
		strings.Repeat("z", 44),
		strings.Repeat("z", 45),
		"1" + strings.Repeat("z", 43),
		strings.Repeat("2", 32),
		max32Plus1,
	}
	for z := 1; z < 32; z++ {
		var v [32]byte
		v[z-1] = 1 // requires z-1 leading zeros, so prepending z '1's overflows into byte z-1
		s := strings.Repeat("1", z) + strings.TrimLeft(encode32Scalar(&v), "1")
		bad32 = append(bad32, s)
	}

	bad64 := []string{
		"",
		strings.Repeat("1", 63),
		strings.Repeat("1", 65),
		strings.Repeat("z", 88),
		strings.Repeat("z", 89),
		"1" + strings.Repeat("z", 87),
		strings.Repeat("2", 64),
		max64Plus1,
	}
	for z := 1; z < 64; z++ {
		var v [64]byte
		v[z-1] = 1
		s := strings.Repeat("1", z) + strings.TrimLeft(encode64Scalar(&v), "1")
		bad64 = append(bad64, s)
	}

	for _, tc := range amd64Codecs() {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.available {
				t.Skipf("%s not supported on this CPU", tc.name)
			}
			for _, s := range bad32 {
				wantOut, wantErr := decode32Scalar(s)
				gotOut, gotErr := tc.decode32(s)
				if gotErr != wantErr || gotOut != wantOut {
					t.Fatalf("decode32(%q) = (%x, %v), want (%x, %v)", s, gotOut, gotErr, wantOut, wantErr)
				}
			}
			for _, s := range bad64 {
				wantOut, wantErr := decode64Scalar(s)
				gotOut, gotErr := tc.decode64(s)
				if gotErr != wantErr || gotOut != wantOut {
					t.Fatalf("decode64(%q) = (%x, %v), want (%x, %v)", s, gotOut, gotErr, wantOut, wantErr)
				}
			}
		})
	}
}

func TestAMD64InvalidCharacterEveryIndex(t *testing.T) {
	badChars := []byte{
		0x00, 0x01, 0x1f, ' ', '/', '0', ':', '@', 'I', 'O', '[', '`', 'l', '{', 0x7f,
		0x80, 0x81, '1' | 0x80, 'A' | 0x80, 'z' | 0x80, 0xc0, 0xfe, 0xff,
	}

	var max32 [32]byte
	for i := range max32 {
		max32[i] = 0xff
	}
	base44 := []byte(encode32Scalar(&max32))
	base32 := []byte(strings.Repeat("1", 32))

	var max64 [64]byte
	for i := range max64 {
		max64[i] = 0xff
	}
	base88 := []byte(encode64Scalar(&max64))
	base64s := []byte(strings.Repeat("1", 64))

	for _, tc := range amd64Codecs() {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.available {
				t.Skipf("%s not supported on this CPU", tc.name)
			}

			// Every index 0..43 for Decode32 (both len 44 and len 32), plus multiple invalid chars.
			for idx := 0; idx < 44; idx++ {
				for _, ch := range badChars {
					b := append([]byte(nil), base44...)
					b[idx] = ch
					if idx+1 < 44 {
						b[idx+1] = 0xff // second invalid char: must still report idx!
					}
					_, err := tc.decode32(string(b))
					var ice InvalidCharacterError
					if !errors.As(err, &ice) || ice.Char != ch || ice.Index != idx {
						t.Fatalf("decode32 len=44 idx=%d ch=0x%02x: got %v, want InvalidCharacterError{0x%02x, %d}", idx, ch, err, ch, idx)
					}

					if idx < 32 {
						b32 := append([]byte(nil), base32...)
						b32[idx] = ch
						_, err = tc.decode32(string(b32))
						if !errors.As(err, &ice) || ice.Char != ch || ice.Index != idx {
							t.Fatalf("decode32 len=32 idx=%d ch=0x%02x: got %v, want InvalidCharacterError{0x%02x, %d}", idx, ch, err, ch, idx)
						}
					}
				}
			}

			// Sweep all 256 byte values at representative positions in Decode32.
			for bval := 0; bval < 256; bval++ {
				if decodeTable[bval] >= 0 {
					continue
				}
				for _, idx := range []int{0, 1, 15, 16, 31, 32, 43} {
					b := append([]byte(nil), base44...)
					b[idx] = byte(bval)
					_, err := tc.decode32(string(b))
					var ice InvalidCharacterError
					if !errors.As(err, &ice) || ice.Char != byte(bval) || ice.Index != idx {
						t.Fatalf("decode32 byte=0x%02x idx=%d: got %v", bval, idx, err)
					}
				}
			}

			// Every index 0..87 for Decode64 (both len 88 and len 64), plus multiple invalid chars.
			for idx := 0; idx < 88; idx++ {
				for _, ch := range badChars {
					b := append([]byte(nil), base88...)
					b[idx] = ch
					if idx+1 < 88 {
						b[idx+1] = 0x80
					}
					_, err := tc.decode64(string(b))
					var ice InvalidCharacterError
					if !errors.As(err, &ice) || ice.Char != ch || ice.Index != idx {
						t.Fatalf("decode64 len=88 idx=%d ch=0x%02x: got %v, want InvalidCharacterError{0x%02x, %d}", idx, ch, err, ch, idx)
					}

					if idx < 64 {
						b64 := append([]byte(nil), base64s...)
						b64[idx] = ch
						_, err = tc.decode64(string(b64))
						if !errors.As(err, &ice) || ice.Char != ch || ice.Index != idx {
							t.Fatalf("decode64 len=64 idx=%d ch=0x%02x: got %v, want InvalidCharacterError{0x%02x, %d}", idx, ch, err, ch, idx)
						}
					}
				}
			}

			// Sweep all 256 byte values at representative positions in Decode64.
			for bval := 0; bval < 256; bval++ {
				if decodeTable[bval] >= 0 {
					continue
				}
				for _, idx := range []int{0, 15, 31, 32, 63, 64, 87} {
					b := append([]byte(nil), base88...)
					b[idx] = byte(bval)
					_, err := tc.decode64(string(b))
					var ice InvalidCharacterError
					if !errors.As(err, &ice) || ice.Char != byte(bval) || ice.Index != idx {
						t.Fatalf("decode64 byte=0x%02x idx=%d: got %v", bval, idx, err)
					}
				}
			}
		})
	}
}

func TestAMD64UnalignedAndPageBoundary(t *testing.T) {
	pageSize := syscall.Getpagesize()
	// Allocate 3 contiguous pages: [guard0 (PROT_NONE)] [rw page] [guard2 (PROT_NONE)].
	mem, err := syscall.Mmap(-1, 0, 3*pageSize, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_ANON|syscall.MAP_PRIVATE)
	if err != nil {
		t.Skipf("mmap unavailable: %v", err)
	}
	defer syscall.Munmap(mem)

	if err := syscall.Mprotect(mem[:pageSize], syscall.PROT_NONE); err != nil {
		t.Fatalf("mprotect guard0: %v", err)
	}
	if err := syscall.Mprotect(mem[2*pageSize:], syscall.PROT_NONE); err != nil {
		t.Fatalf("mprotect guard2: %v", err)
	}
	rw := mem[pageSize : 2*pageSize]

	rng := rand.New(rand.NewSource(99))
	var samples32 [][32]byte
	for z := 0; z <= 32; z++ {
		var v [32]byte
		if z < 32 {
			rng.Read(v[z:])
			if v[z] == 0 {
				v[z] = 1
			}
		}
		samples32 = append(samples32, v)
	}
	var samples64 [][64]byte
	for z := 0; z <= 64; z++ {
		var v [64]byte
		if z < 64 {
			rng.Read(v[z:])
			if v[z] == 0 {
				v[z] = 1
			}
		}
		samples64 = append(samples64, v)
	}

	for _, tc := range amd64Codecs() {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.available {
				t.Skipf("%s not supported on this CPU", tc.name)
			}

			for _, v := range samples32 {
				// Input [32]byte right at start of rw page and right at end of rw page.
				copy(rw[:32], v[:])
				want := encode32Scalar(&v)
				if got := tc.encode32((*[32]byte)(rw[:32])); got != want {
					t.Fatalf("page-start encode32 = %q, want %q", got, want)
				}
				copy(rw[pageSize-32:], v[:])
				if got := tc.encode32((*[32]byte)(rw[pageSize-32:])); got != want {
					t.Fatalf("page-end encode32 = %q, want %q", got, want)
				}

				// String slice right at start of rw page, right at end of rw page, and unaligned offsets 1..63.
				n := len(want)
				copy(rw[:n], want)
				sStart := unsafe.String(&rw[0], n)
				if got, err := tc.decode32(sStart); err != nil || got != v {
					t.Fatalf("page-start decode32(%q) = (%x, %v)", want, got, err)
				}

				copy(rw[pageSize-n:], want)
				sEnd := unsafe.String(&rw[pageSize-n], n)
				if got, err := tc.decode32(sEnd); err != nil || got != v {
					t.Fatalf("page-end decode32(%q) = (%x, %v)", want, got, err)
				}

				for off := 1; off < 64; off++ {
					copy(rw[off:off+n], want)
					sOff := unsafe.String(&rw[off], n)
					if got, err := tc.decode32(sOff); err != nil || got != v {
						t.Fatalf("unaligned off=%d decode32 = (%x, %v)", off, got, err)
					}
				}
			}

			for _, v := range samples64 {
				copy(rw[:64], v[:])
				want := encode64Scalar(&v)
				if got := tc.encode64((*[64]byte)(rw[:64])); got != want {
					t.Fatalf("page-start encode64 = %q, want %q", got, want)
				}
				copy(rw[pageSize-64:], v[:])
				if got := tc.encode64((*[64]byte)(rw[pageSize-64:])); got != want {
					t.Fatalf("page-end encode64 = %q, want %q", got, want)
				}

				n := len(want)
				copy(rw[:n], want)
				sStart := unsafe.String(&rw[0], n)
				if got, err := tc.decode64(sStart); err != nil || got != v {
					t.Fatalf("page-start decode64(%q) = (%x, %v)", want, got, err)
				}

				copy(rw[pageSize-n:], want)
				sEnd := unsafe.String(&rw[pageSize-n], n)
				if got, err := tc.decode64(sEnd); err != nil || got != v {
					t.Fatalf("page-end decode64(%q) = (%x, %v)", want, got, err)
				}

				for off := 1; off < 64; off++ {
					copy(rw[off:off+n], want)
					sOff := unsafe.String(&rw[off], n)
					if got, err := tc.decode64(sOff); err != nil || got != v {
						t.Fatalf("unaligned off=%d decode64 = (%x, %v)", off, got, err)
					}
				}
			}
		})
	}
}

func BenchmarkAMD64Backends(b *testing.B) {
	backends := []fixedCodec{
		{
			name:           "Scalar",
			available:      true,
			encode32:       encode32Scalar,
			appendEncode32: appendEncode32Scalar,
			encode64:       encode64Scalar,
			appendEncode64: appendEncode64Scalar,
			decode32:       decode32Scalar,
			decode64:       decode64Scalar,
		},
	}
	backends = append(backends, amd64Codecs()...)

	for _, bc := range backends {
		if !bc.available {
			continue
		}
		b.Run(bc.name+"/Encode32", func(b *testing.B) {
			b.SetBytes(32)
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchStr32 = bc.encode32(&benchSrc32)
			}
		})
		b.Run(bc.name+"/AppendEncode32", func(b *testing.B) {
			b.SetBytes(32)
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchSinkB = bc.appendEncode32(benchDstBuf[:0], &benchSrc32)
			}
		})
		b.Run(bc.name+"/Decode32", func(b *testing.B) {
			b.SetBytes(int64(len(benchStr32)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchSink32, _ = bc.decode32(benchStr32)
			}
		})
		b.Run(bc.name+"/Encode64", func(b *testing.B) {
			b.SetBytes(64)
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchStr64 = bc.encode64(&benchSrc64)
			}
		})
		b.Run(bc.name+"/AppendEncode64", func(b *testing.B) {
			b.SetBytes(64)
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchSinkB = bc.appendEncode64(benchDstBuf[:0], &benchSrc64)
			}
		})
		b.Run(bc.name+"/Decode64", func(b *testing.B) {
			b.SetBytes(int64(len(benchStr64)))
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				benchSink64, _ = bc.decode64(benchStr64)
			}
		})
	}
}
