// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

// Fixed-width implementations, overridden at init time by architecture-specific
// SIMD backends when available.
var (
	encode32Impl       = encode32Scalar
	appendEncode32Impl = appendEncode32Scalar
	encode64Impl       = encode64Scalar
	appendEncode64Impl = appendEncode64Scalar
	decode32Impl       = decode32Scalar
	decode64Impl       = decode64Scalar
	activeBackend      = "scalar"
)

// Backend returns the name of the active fixed-width backend ("scalar", "neon", "avx2", or "avx512").
func Backend() string {
	return activeBackend
}

// Encode encodes src using the Bitcoin alphabet.
// 32- and 64-byte slices automatically use the SIMD-accelerated fixed-width fast paths.
func Encode(src []byte) string {
	switch len(src) {
	case 32:
		return encode32Impl((*[32]byte)(src))
	case 64:
		return encode64Impl((*[64]byte)(src))
	default:
		return encodeGeneral(src)
	}
}

// AppendEncode appends the Bitcoin-alphabet base58 encoding of src to dst
// and returns the extended buffer.
func AppendEncode(dst, src []byte) []byte {
	switch len(src) {
	case 32:
		return appendEncode32Impl(dst, (*[32]byte)(src))
	case 64:
		return appendEncode64Impl(dst, (*[64]byte)(src))
	default:
		return appendEncodeGeneral(dst, src)
	}
}

// Decode decodes a Bitcoin-alphabet base58 string.
func Decode(s string) ([]byte, error) {
	return decodeGeneral(s)
}

// AppendDecode appends the decoded bytes of s to dst and returns the extended buffer.
func AppendDecode(dst []byte, s string) ([]byte, error) {
	return appendDecodeGeneral(dst, s)
}

// Encode32 encodes a fixed 32-byte value.
func Encode32(src *[32]byte) string { return encode32Impl(src) }

// AppendEncode32 appends the base58 encoding of a fixed 32-byte value to dst.
func AppendEncode32(dst []byte, src *[32]byte) []byte { return appendEncode32Impl(dst, src) }

// Encode64 encodes a fixed 64-byte value.
func Encode64(src *[64]byte) string { return encode64Impl(src) }

// AppendEncode64 appends the base58 encoding of a fixed 64-byte value to dst.
func AppendEncode64(dst []byte, src *[64]byte) []byte { return appendEncode64Impl(dst, src) }

// Decode32 decodes s, which must canonically represent a 32-byte value.
func Decode32(s string) ([32]byte, error) { return decode32Impl(s) }

// Decode64 decodes s, which must canonically represent a 64-byte value.
func Decode64(s string) ([64]byte, error) { return decode64Impl(s) }
