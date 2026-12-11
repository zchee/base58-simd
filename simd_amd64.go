// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

//go:build amd64 && goexperiment.simd

package base58

import (
	"simd/archsimd"
	"unsafe"
)

func init() {
	switch {
	case archsimd.X86.AVX512() && archsimd.X86.AVX512VBMI():
		encode32Impl = encode32AVX512
		appendEncode32Impl = appendEncode32AVX512
		encode64Impl = encode64AVX512
		appendEncode64Impl = appendEncode64AVX512
		decode32Impl = decode32AVX512
		decode64Impl = decode64AVX512
		activeBackend = "avx512"
	case archsimd.X86.AVX2():
		encode32Impl = encode32AVX2
		appendEncode32Impl = appendEncode32AVX2
		encode64Impl = encode64AVX2
		appendEncode64Impl = appendEncode64AVX2
		decode32Impl = decode32AVX2
		decode64Impl = decode64AVX2
		activeBackend = "avx2"
	}
}

// ---------------------------------------------------------------------------
// Assembly kernels.
//
// Encoding is split in two stages: MAC converts the big-endian input words into
// radix-58^5 limb accumulators (I[1..N], I[0] left zero), FIN normalizes the
// limbs, extracts the base-58 digits, maps them to ASCII and stores them.
//
// Decoding is split into VAL (validate + map characters to digit values and
// right-align them in a 45/90-byte digit buffer) and PCK (pack 5 digits into
// radix-58^5 limbs, multiply-accumulate into base-2^32 words, propagate carries
// and emit the big-endian output).

//go:noescape
func encode32MACAVX512(I *[9]uint64, src *[32]byte) (inZeros int)

//go:noescape
func encode32FINAVX512(out *byte, I *[9]uint64, inZeros int) (n int)

//go:noescape
func encode64MACAVX512(I *[18]uint64, src *[64]byte) (inZeros int)

//go:noescape
func encode64FINAVX512(out *byte, I *[18]uint64, inZeros int) (n int)

//go:noescape
func encode32MACAVX2(I *[9]uint64, src *[32]byte) (inZeros int)

//go:noescape
func encode64MACAVX2(I *[18]uint64, src *[64]byte) (inZeros int)

//go:noescape
func decode64VALIDAVX512(digits *[128]byte, p *byte, slen int) (rc int, zeros int)

//go:noescape
func decode64PACKAVX512(out *[64]byte, digits *[128]byte, zeros int) (rc int)

//go:noescape
func decode32VALIDAVX512(digits *[64]byte, p *byte, slen int) (rc int, zeros int)

//go:noescape
func decode32PACKAVX512(out *[32]byte, digits *[64]byte, zeros int) (rc int)

// Kernel return codes used by the decode stages.
const (
	rcOK          = 0
	rcBadLength   = 1
	rcOverflow    = 2
	rcCharBase    = 0x100
	rcAllZeroes32 = 0x200 // slen == 32 and every character is '1'
	rcAllZeroes64 = 0x201 // slen == 64 and every character is '1'
)

func decodeKernelErr(rc int, s string) error {
	switch rc {
	case rcBadLength:
		return ErrInvalidLength
	case rcOverflow:
		return ErrOverflow
	case rcAllZeroes32, rcAllZeroes64:
		return nil
	default:
		idx := rc - rcCharBase
		return InvalidCharacterError{Char: s[idx], Index: idx}
	}
}

// --- encode32 ---

func encode32KernelAVX512(out *byte, src *[32]byte) int {
	var I [9]uint64
	inZeros := encode32MACAVX512(&I, src)
	return encode32FINAVX512(out, &I, inZeros)
}

func encode32AVX512(src *[32]byte) string {
	var buf [MaxEncodedLen32]byte
	n := encode32KernelAVX512(&buf[0], src)
	return string(buf[:n])
}

func appendEncode32AVX512(dst []byte, src *[32]byte) []byte {
	l := len(dst)
	if cap(dst)-l >= MaxEncodedLen32 {
		ext := dst[:l+MaxEncodedLen32]
		n := encode32KernelAVX512(&ext[l], src)
		return dst[:l+n]
	}
	var buf [MaxEncodedLen32]byte
	n := encode32KernelAVX512(&buf[0], src)
	return append(dst, buf[:n]...)
}

func encode64KernelAVX512(out *byte, src *[64]byte) int {
	var I [18]uint64
	inZeros := encode64MACAVX512(&I, src)
	return encode64FINAVX512(out, &I, inZeros)
}

func encode64AVX512(src *[64]byte) string {
	var buf [MaxEncodedLen64]byte
	n := encode64KernelAVX512(&buf[0], src)
	return string(buf[:n])
}

func appendEncode64AVX512(dst []byte, src *[64]byte) []byte {
	l := len(dst)
	if cap(dst)-l >= MaxEncodedLen64 {
		ext := dst[:l+MaxEncodedLen64]
		n := encode64KernelAVX512(&ext[l], src)
		return dst[:l+n]
	}
	var buf [MaxEncodedLen64]byte
	n := encode64KernelAVX512(&buf[0], src)
	return append(dst, buf[:n]...)
}

func decode32AVX512(s string) ([32]byte, error) {
	var out [32]byte
	n := len(s)
	if n < MinEncodedLen32 || n > MaxEncodedLen32 {
		return out, ErrInvalidLength
	}
	var digits [64]byte
	rc, zeros := decode32VALIDAVX512(&digits, unsafe.StringData(s), n)
	if rc == rcOK {
		rc = decode32PACKAVX512(&out, &digits, zeros)
	}
	if rc == rcOK || rc == rcAllZeroes32 {
		return out, nil
	}
	return out, decodeKernelErr(rc, s)
}

func decode64AVX512(s string) ([64]byte, error) {
	var out [64]byte
	n := len(s)
	if n < MinEncodedLen64 || n > MaxEncodedLen64 {
		return out, ErrInvalidLength
	}
	var digits [128]byte
	rc, zeros := decode64VALIDAVX512(&digits, unsafe.StringData(s), n)
	if rc == rcOK {
		rc = decode64PACKAVX512(&out, &digits, zeros)
	}
	if rc == rcOK || rc == rcAllZeroes64 {
		return out, nil
	}
	return out, decodeKernelErr(rc, s)
}

// --- AVX2 ---

func encode32KernelAVX2(out *byte, src *[32]byte) int {
	var I [9]uint64
	inZeros := encode32MACAVX2(&I, src)
	var buf [45]byte
	skip := finishEncode32To(&I, inZeros, &buf)
	copy(unsafe.Slice(out, MaxEncodedLen32), buf[skip:45])
	return 45 - skip
}

func encode32AVX2(src *[32]byte) string {
	var buf [MaxEncodedLen32]byte
	n := encode32KernelAVX2(&buf[0], src)
	return string(buf[:n])
}

func appendEncode32AVX2(dst []byte, src *[32]byte) []byte {
	l := len(dst)
	if cap(dst)-l >= MaxEncodedLen32 {
		ext := dst[:l+MaxEncodedLen32]
		n := encode32KernelAVX2(&ext[l], src)
		return dst[:l+n]
	}
	var buf [MaxEncodedLen32]byte
	n := encode32KernelAVX2(&buf[0], src)
	return append(dst, buf[:n]...)
}

func encode64KernelAVX2(out *byte, src *[64]byte) int {
	var I [18]uint64
	inZeros := encode64MACAVX2(&I, src)
	var buf [90]byte
	skip := finishEncode64To(&I, inZeros, &buf)
	copy(unsafe.Slice(out, MaxEncodedLen64), buf[skip:90])
	return 90 - skip
}

func encode64AVX2(src *[64]byte) string {
	var buf [MaxEncodedLen64]byte
	n := encode64KernelAVX2(&buf[0], src)
	return string(buf[:n])
}

func appendEncode64AVX2(dst []byte, src *[64]byte) []byte {
	l := len(dst)
	if cap(dst)-l >= MaxEncodedLen64 {
		ext := dst[:l+MaxEncodedLen64]
		n := encode64KernelAVX2(&ext[l], src)
		return dst[:l+n]
	}
	var buf [MaxEncodedLen64]byte
	n := encode64KernelAVX2(&buf[0], src)
	return append(dst, buf[:n]...)
}

func decode32AVX2(s string) ([32]byte, error) {
	return decode32Scalar(s)
}

func decode64AVX2(s string) ([64]byte, error) {
	return decode64Scalar(s)
}

// Tables used by the assembly kernels.
var (
	// simdAlphabet64 is the Bitcoin alphabet padded to 64 bytes (VPERMB source).
	simdAlphabet64 = [64]uint8{
		0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0x41, 0x42, 0x43, 0x44, 0x45, 0x46, 0x47,
		0x48, 0x4a, 0x4b, 0x4c, 0x4d, 0x4e, 0x50, 0x51, 0x52, 0x53, 0x54, 0x55, 0x56, 0x57, 0x58, 0x59,
		0x5a, 0x61, 0x62, 0x63, 0x64, 0x65, 0x66, 0x67, 0x68, 0x69, 0x6a, 0x6b, 0x6d, 0x6e, 0x6f, 0x70,
		0x71, 0x72, 0x73, 0x74, 0x75, 0x76, 0x77, 0x78, 0x79, 0x7a, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00,
	}

	// simdDecLo64/simdDecHi64 map character low 6 bits to digit values (0xff = invalid).
	simdDecLo64 = [64]uint8{
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0x00, 0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff,
	}

	simdDecHi64 = [64]uint8{
		0xff, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10, 0xff, 0x11, 0x12, 0x13, 0x14, 0x15, 0xff,
		0x16, 0x17, 0x18, 0x19, 0x1a, 0x1b, 0x1c, 0x1d, 0x1e, 0x1f, 0x20, 0xff, 0xff, 0xff, 0xff, 0xff,
		0xff, 0x21, 0x22, 0x23, 0x24, 0x25, 0x26, 0x27, 0x28, 0x29, 0x2a, 0x2b, 0xff, 0x2c, 0x2d, 0x2e,
		0x2f, 0x30, 0x31, 0x32, 0x33, 0x34, 0x35, 0x36, 0x37, 0x38, 0x39, 0xff, 0xff, 0xff, 0xff, 0xff,
	}
)
