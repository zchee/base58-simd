// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

// Encode encodes src using the Bitcoin alphabet.
func Encode(src []byte) string {
	return encodeGeneral(src)
}

// AppendEncode appends the Bitcoin-alphabet base58 encoding of src to dst
// and returns the extended buffer.
func AppendEncode(dst, src []byte) []byte {
	return appendEncodeGeneral(dst, src)
}

// Decode decodes a Bitcoin-alphabet base58 string.
func Decode(s string) ([]byte, error) {
	return decodeGeneral(s)
}

// AppendDecode appends the decoded bytes of s to dst and returns the extended
// buffer.
func AppendDecode(dst []byte, s string) ([]byte, error) {
	return appendDecodeGeneral(dst, s)
}
