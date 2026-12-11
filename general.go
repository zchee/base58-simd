// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

// encodeGeneral converts arbitrary-length bytes to base58.
func encodeGeneral(src []byte) string {
	if len(src) == 0 {
		return ""
	}
	var stack [128]byte
	buf := appendEncodeGeneral(stack[:0], src)
	return string(buf)
}

// appendEncodeGeneral appends the base58 encoding of src to dst.
func appendEncodeGeneral(dst, src []byte) []byte {
	if len(src) == 0 {
		return dst
	}
	zeros := 0
	for zeros < len(src) && src[zeros] == 0 {
		zeros++
	}
	for i := 0; i < zeros; i++ {
		dst = append(dst, Alphabet[0])
	}
	if zeros == len(src) {
		return dst
	}

	var bStack [128]byte
	var b []byte
	rem := src[zeros:]
	if len(rem) <= len(bStack) {
		b = bStack[:len(rem)]
	} else {
		b = make([]byte, len(rem))
	}
	copy(b, rem)

	start := len(dst)
	for len(b) > 0 {
		carry := 0
		for i := 0; i < len(b); i++ {
			acc := carry<<8 | int(b[i])
			b[i] = byte(acc / 58)
			carry = acc % 58
		}
		dst = append(dst, Alphabet[carry])
		n := 0
		for n < len(b) && b[n] == 0 {
			n++
		}
		b = b[n:]
	}
	out := dst[start:]
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return dst
}

// decodeGeneral decodes a base58 string of arbitrary length.
func decodeGeneral(s string) ([]byte, error) {
	if len(s) == 0 {
		return []byte{}, nil
	}
	return appendDecodeGeneral(nil, s)
}

// appendDecodeGeneral appends the decoded bytes of s to dst.
func appendDecodeGeneral(dst []byte, s string) ([]byte, error) {
	for i := 0; i < len(s); i++ {
		if decodeTable[s[i]] < 0 {
			return dst, InvalidCharacterError{Char: s[i], Index: i}
		}
	}
	zeros := 0
	for zeros < len(s) && s[zeros] == Alphabet[0] {
		zeros++
	}
	var bStack [128]byte
	capEst := (len(s)-zeros)*733/1000 + 1
	var b []byte
	if capEst <= len(bStack) {
		b = bStack[:0]
	} else {
		b = make([]byte, 0, capEst)
	}
	for i := zeros; i < len(s); i++ {
		carry := uint64(decodeTable[s[i]])
		for j := 0; j < len(b); j++ {
			carry += uint64(b[j]) * 58
			b[j] = byte(carry)
			carry >>= 8
		}
		for carry > 0 {
			b = append(b, byte(carry))
			carry >>= 8
		}
	}
	for i := 0; i < zeros; i++ {
		dst = append(dst, 0)
	}
	for i := len(b) - 1; i >= 0; i-- {
		dst = append(dst, b[i])
	}
	return dst, nil
}
