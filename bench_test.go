// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import (
	"fmt"
	"testing"
)

var (
	benchSrc32  [32]byte
	benchSrc64  [64]byte
	benchStr32  string
	benchStr64  string
	benchDstBuf = make([]byte, 0, 128)
	benchSinkB  []byte
	benchSink32 [32]byte
	benchSink64 [64]byte
)

func init() {
	for i := range benchSrc32 {
		benchSrc32[i] = byte(i*7 + 1)
	}
	for i := range benchSrc64 {
		benchSrc64[i] = byte(i*7 + 1)
	}
	benchStr32 = encode32Scalar(&benchSrc32)
	benchStr64 = encode64Scalar(&benchSrc64)
}

func BenchmarkEncode32(b *testing.B) {
	b.SetBytes(32)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchStr32 = Encode32(&benchSrc32)
	}
}

func BenchmarkAppendEncode32(b *testing.B) {
	b.SetBytes(32)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchSinkB = AppendEncode32(benchDstBuf[:0], &benchSrc32)
	}
}

func BenchmarkDecode32(b *testing.B) {
	b.SetBytes(int64(len(benchStr32)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchSink32, _ = Decode32(benchStr32)
	}
}

func BenchmarkEncode64(b *testing.B) {
	b.SetBytes(64)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchStr64 = Encode64(&benchSrc64)
	}
}

func BenchmarkAppendEncode64(b *testing.B) {
	b.SetBytes(64)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchSinkB = AppendEncode64(benchDstBuf[:0], &benchSrc64)
	}
}

func BenchmarkDecode64(b *testing.B) {
	b.SetBytes(int64(len(benchStr64)))
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		benchSink64, _ = Decode64(benchStr64)
	}
}

func BenchmarkEncodeVarLen(b *testing.B) {
	for _, size := range []int{16, 32, 64, 128, 256, 1024, 4096} {
		src := make([]byte, size)
		for i := range src {
			src[i] = byte(i*13 + 3)
		}
		b.Run(fmt.Sprintf("%dB", size), func(b *testing.B) {
			b.SetBytes(int64(size))
			b.ReportAllocs()
			buf := make([]byte, 0, size*2)
			for i := 0; i < b.N; i++ {
				benchSinkB = AppendEncode(buf[:0], src)
			}
		})
	}
}

func BenchmarkDecodeVarLen(b *testing.B) {
	for _, size := range []int{16, 32, 64, 128, 256, 1024, 4096} {
		src := make([]byte, size)
		for i := range src {
			src[i] = byte(i*13 + 3)
		}
		enc := Encode(src)
		b.Run(fmt.Sprintf("%dB", size), func(b *testing.B) {
			b.SetBytes(int64(len(enc)))
			b.ReportAllocs()
			buf := make([]byte, 0, size+16)
			for i := 0; i < b.N; i++ {
				benchSinkB, _ = AppendDecode(buf[:0], enc)
			}
		})
	}
}
