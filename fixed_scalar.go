// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import "encoding/binary"

const (
	d581 = 58
	d582 = 3364
	d583 = 195112
	d584 = 11316496
)

func words32(src *[32]byte) (w [8]uint32) {
	w[0] = binary.BigEndian.Uint32(src[0:4])
	w[1] = binary.BigEndian.Uint32(src[4:8])
	w[2] = binary.BigEndian.Uint32(src[8:12])
	w[3] = binary.BigEndian.Uint32(src[12:16])
	w[4] = binary.BigEndian.Uint32(src[16:20])
	w[5] = binary.BigEndian.Uint32(src[20:24])
	w[6] = binary.BigEndian.Uint32(src[24:28])
	w[7] = binary.BigEndian.Uint32(src[28:32])
	return w
}

func words64(src *[64]byte) (w [16]uint32) {
	for i := range w {
		w[i] = binary.BigEndian.Uint32(src[4*i:])
	}
	return w
}

// mac32Scalar computes base-58^5 limb accumulators I[0..8] for a 32-byte value.
// Notice encTable32 is upper-triangular-like: row i has leading zeros for j < i-1,
// which we still keep simple and branch-free for the scalar baseline.
func mac32Scalar(words *[8]uint32) (I [9]uint64) {
	for i := 0; i < 8; i++ {
		w := uint64(words[i])
		if w == 0 {
			continue
		}
		row := &encTable32[i]
		for j := 0; j < 8; j++ {
			I[j+1] += w * uint64(row[j])
		}
	}
	return I
}

// mac64Scalar computes base-58^5 limb accumulators I[0..17] for a 64-byte value
// in two 8-word passes with an intermediate reduction on I[16] to prevent u64 overflow.
func mac64Scalar(words *[16]uint32) (I [18]uint64) {
	for pass := 0; pass < 2; pass++ {
		for i := pass * 8; i < pass*8+8; i++ {
			w := uint64(words[i])
			if w == 0 {
				continue
			}
			row := &encTable64[i]
			for j := 0; j < 17; j++ {
				I[j+1] += w * uint64(row[j])
			}
		}
		I[15] += I[16] / radixB
		I[16] %= radixB
	}
	return I
}

// limbDigits writes the five base-58 digits of v (< 58^5) to dst, most significant first.
func limbDigits(dst *[5]byte, v uint32) {
	q4 := uint32((uint64(v) * magicM4) >> magicS4)
	dst[0] = byte(q4)
	v -= q4 * d584
	q3 := uint32((uint64(v) * magicM3) >> magicS3)
	dst[1] = byte(q3)
	v -= q3 * d583
	q2 := uint32((uint64(v) * magicM2) >> magicS2)
	dst[2] = byte(q2)
	v -= q2 * d582
	q1 := uint32((uint64(v) * magicM1) >> magicS1)
	dst[3] = byte(q1)
	dst[4] = byte(v - q1*d581)
}

// finishEncode32To normalizes I, writes ASCII characters into buf[skip:45], and returns skip.
func finishEncode32To(I *[9]uint64, inZeros int, buf *[45]byte) int {
	for k := 8; k >= 1; k-- {
		I[k-1] += I[k] / radixB
		I[k] %= radixB
	}
	var raw [45]byte
	for i := 0; i < 9; i++ {
		limbDigits((*[5]byte)(raw[5*i:]), uint32(I[i]))
	}
	rawZeros := 0
	for rawZeros < 45 && raw[rawZeros] == 0 {
		rawZeros++
	}
	skip := rawZeros - inZeros
	for i := skip; i < 45; i++ {
		buf[i] = Alphabet[raw[i]]
	}
	return skip
}

// finishEncode64To normalizes I, writes ASCII characters into buf[skip:90], and returns skip.
func finishEncode64To(I *[18]uint64, inZeros int, buf *[90]byte) int {
	for k := 17; k >= 1; k-- {
		I[k-1] += I[k] / radixB
		I[k] %= radixB
	}
	var raw [90]byte
	for i := 0; i < 18; i++ {
		limbDigits((*[5]byte)(raw[5*i:]), uint32(I[i]))
	}
	rawZeros := 0
	for rawZeros < 90 && raw[rawZeros] == 0 {
		rawZeros++
	}
	skip := rawZeros - inZeros
	for i := skip; i < 90; i++ {
		buf[i] = Alphabet[raw[i]]
	}
	return skip
}

func countLeadingZeroBytes32(src *[32]byte) int {
	for i := 0; i < 32; i++ {
		if src[i] != 0 {
			return i
		}
	}
	return 32
}

func countLeadingZeroBytes64(src *[64]byte) int {
	for i := 0; i < 64; i++ {
		if src[i] != 0 {
			return i
		}
	}
	return 64
}

func encode32Scalar(src *[32]byte) string {
	inZeros := countLeadingZeroBytes32(src)
	w := words32(src)
	I := mac32Scalar(&w)
	var buf [45]byte
	skip := finishEncode32To(&I, inZeros, &buf)
	return string(buf[skip:45])
}

func appendEncode32Scalar(dst []byte, src *[32]byte) []byte {
	inZeros := countLeadingZeroBytes32(src)
	w := words32(src)
	I := mac32Scalar(&w)
	var buf [45]byte
	skip := finishEncode32To(&I, inZeros, &buf)
	return append(dst, buf[skip:45]...)
}

func encode64Scalar(src *[64]byte) string {
	inZeros := countLeadingZeroBytes64(src)
	w := words64(src)
	I := mac64Scalar(&w)
	var buf [90]byte
	skip := finishEncode64To(&I, inZeros, &buf)
	return string(buf[skip:90])
}

func appendEncode64Scalar(dst []byte, src *[64]byte) []byte {
	inZeros := countLeadingZeroBytes64(src)
	w := words64(src)
	I := mac64Scalar(&w)
	var buf [90]byte
	skip := finishEncode64To(&I, inZeros, &buf)
	return append(dst, buf[skip:90]...)
}

// decode32Scalar decodes s into [32]byte using Firedancer radix-58^5 -> 2^32 matrix conversion.
func decode32Scalar(s string) ([32]byte, error) {
	var out [32]byte
	n := len(s)
	if n < MinEncodedLen32 || n > MaxEncodedLen32 {
		return out, ErrInvalidLength
	}
	var digits [45]byte
	pad := 45 - n
	for i := 0; i < n; i++ {
		v := decodeTable[s[i]]
		if v < 0 {
			return out, InvalidCharacterError{Char: s[i], Index: i}
		}
		digits[pad+i] = byte(v)
	}
	zeros := 0
	for zeros < n && s[zeros] == Alphabet[0] {
		zeros++
	}
	if zeros == n {
		if n != 32 {
			return out, ErrInvalidLength
		}
		return out, nil
	}
	if zeros >= 32 {
		return out, ErrInvalidLength
	}

	var limbs [9]uint32
	for i := 0; i < 9; i++ {
		d := digits[5*i : 5*i+5 : 5*i+5]
		limbs[i] = (((uint32(d[0])*58+uint32(d[1]))*58+uint32(d[2]))*58+uint32(d[3]))*58 + uint32(d[4])
	}

	var acc [8]uint64
	for i := 0; i < 9; i++ {
		l := uint64(limbs[i])
		if l == 0 {
			continue
		}
		row := &decTable32[i]
		for j := 0; j < 8; j++ {
			acc[j] += l * uint64(row[j])
		}
	}
	for j := 7; j >= 1; j-- {
		acc[j-1] += acc[j] >> 32
		acc[j] &= 0xffffffff
	}
	if acc[0]>>32 != 0 {
		return out, ErrOverflow
	}
	for j := 0; j < 8; j++ {
		binary.BigEndian.PutUint32(out[4*j:], uint32(acc[j]))
	}
	for i := 0; i < zeros; i++ {
		if out[i] != 0 {
			return out, ErrOverflow
		}
	}
	if out[zeros] == 0 {
		return [32]byte{}, ErrInvalidLength
	}
	return out, nil
}

// decode64Scalar decodes s into [64]byte using Firedancer radix-58^5 -> 2^32 matrix conversion.
func decode64Scalar(s string) ([64]byte, error) {
	var out [64]byte
	n := len(s)
	if n < MinEncodedLen64 || n > MaxEncodedLen64 {
		return out, ErrInvalidLength
	}
	var digits [90]byte
	pad := 90 - n
	for i := 0; i < n; i++ {
		v := decodeTable[s[i]]
		if v < 0 {
			return out, InvalidCharacterError{Char: s[i], Index: i}
		}
		digits[pad+i] = byte(v)
	}
	zeros := 0
	for zeros < n && s[zeros] == Alphabet[0] {
		zeros++
	}
	if zeros == n {
		if n != 64 {
			return out, ErrInvalidLength
		}
		return out, nil
	}
	if zeros >= 64 {
		return out, ErrInvalidLength
	}

	var limbs [18]uint32
	for i := 0; i < 18; i++ {
		d := digits[5*i : 5*i+5 : 5*i+5]
		limbs[i] = (((uint32(d[0])*58+uint32(d[1]))*58+uint32(d[2]))*58+uint32(d[3]))*58 + uint32(d[4])
	}

	var acc [16]uint64
	for i := 0; i < 18; i++ {
		l := uint64(limbs[i])
		if l == 0 {
			continue
		}
		row := &decTable64[i]
		for j := 0; j < 16; j++ {
			acc[j] += l * uint64(row[j])
		}
	}
	for j := 15; j >= 1; j-- {
		acc[j-1] += acc[j] >> 32
		acc[j] &= 0xffffffff
	}
	if acc[0]>>32 != 0 {
		return out, ErrOverflow
	}
	for j := 0; j < 16; j++ {
		binary.BigEndian.PutUint32(out[4*j:], uint32(acc[j]))
	}
	for i := 0; i < zeros; i++ {
		if out[i] != 0 {
			return out, ErrOverflow
		}
	}
	if out[zeros] == 0 {
		return [64]byte{}, ErrInvalidLength
	}
	return out, nil
}
