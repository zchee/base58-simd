// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import (
	"encoding/binary"
	"math/bits"
)

// radix58_10 is 58^10 (< 2^59), allowing 10 base58 digits per uint64 limb step.
const (
	radix58_10      uint64 = uint64(radixB) * uint64(radixB) // 430804206899405824
	radix58_10Shift        = 5
	radix58_10Norm  uint64 = radix58_10 << radix58_10Shift // 0xbf50c498ff748000
	radix58_10Inv   uint64 = 0x568df8b76cbf212c            // floor((2^128-1)/radix58_10Norm) - 2^64
)

var encodePairs = func() [d582][2]byte {
	var t [d582][2]byte
	idx := 0
	for i := 0; i < 58; i++ {
		c0 := Alphabet[i]
		for j := 0; j < 58; j++ {
			t[idx] = [2]byte{c0, Alphabet[j]}
			idx++
		}
	}
	return t
}()

// divRadix10 divides (hi<<64 | lo) by radix58_10 (requiring hi < radix58_10)
// using Möller-Granlund pre-inverted 128-by-64 reciprocal multiplication.
// For d = radix58_10Norm (0xbf50c498ff748000), max(u0*(2^64-d) + u1*(1+delta))
// is strictly less than 2^64*(d + 1), which guarantees the true quotient is in
// {q1, q1+1} and a single conditional correction (r > q0) is always exact.
func divRadix10(hi, lo uint64) (quo, rem uint64) {
	u1 := (hi << radix58_10Shift) | (lo >> (64 - radix58_10Shift))
	u0 := lo << radix58_10Shift
	q1, q0 := bits.Mul64(u1, radix58_10Inv)
	q0, c := bits.Add64(q0, u0, 0)
	q1 += u1 + c + 1
	r := u0 - q1*radix58_10Norm
	if r > q0 {
		q1--
		r += radix58_10Norm
	}
	return q1, r >> radix58_10Shift
}

// encodeGeneral converts arbitrary-length bytes to base58.
func encodeGeneral(src []byte) string {
	if len(src) == 0 {
		return ""
	}
	var stack [720]byte
	buf := appendEncodeGeneral(stack[:0], src)
	return string(buf)
}

func write5Digits(dst *[5]byte, v uint32) {
	p1 := v / d582
	r0 := v - p1*d582
	q4 := uint32((uint64(p1) * magicM2) >> magicS2)
	r1 := p1 - q4*d582
	dst[0] = Alphabet[q4]
	pair1 := encodePairs[r1]
	dst[1] = pair1[0]
	dst[2] = pair1[1]
	pair0 := encodePairs[r0]
	dst[3] = pair0[0]
	dst[4] = pair0[1]
}

// write10Digits writes 10 base58 ASCII characters for rem (< 58^10) into dst.
func write10Digits(dst *[10]byte, rem uint64) {
	hi := uint32(rem / radixB)
	lo := uint32(rem - uint64(hi)*radixB)
	write5Digits((*[5]byte)(dst[0:5]), hi)
	write5Digits((*[5]byte)(dst[5:10]), lo)
}

// encodeWordsBackwards writes base58 digits of non-zero big-endian words
// backwards from the end of buf and returns the start index of the digits.
func encodeWordsBackwards(buf []byte, words []uint64) int {
	pos := len(buf)
	// Fuse 4 radix-58^10 division passes per sweep when len(words) >= 4
	// (value >= 2^192 > 58^30, guaranteeing all 4 passes are non-zero).
	// The 4 remainders form independent wavefronts that overlap in OoO execution.
	for len(words) >= 4 {
		var rem0, rem1, rem2, rem3 uint64
		for i := 0; i < len(words); i++ {
			var q0, q1, q2, q3 uint64
			q0, rem0 = divRadix10(rem0, words[i])
			q1, rem1 = divRadix10(rem1, q0)
			q2, rem2 = divRadix10(rem2, q1)
			q3, rem3 = divRadix10(rem3, q2)
			words[i] = q3
		}
		for len(words) > 0 && words[0] == 0 {
			words = words[1:]
		}
		pos -= 40
		write10Digits((*[10]byte)(buf[pos+30:pos+40]), rem0)
		write10Digits((*[10]byte)(buf[pos+20:pos+30]), rem1)
		write10Digits((*[10]byte)(buf[pos+10:pos+20]), rem2)
		write10Digits((*[10]byte)(buf[pos:pos+10]), rem3)
	}
	for len(words) > 0 {
		w0 := words[0]
		q0 := w0 / radix58_10
		rem := w0 - q0*radix58_10
		words[0] = q0
		for i := 1; i < len(words); i++ {
			words[i], rem = divRadix10(rem, words[i])
		}
		if q0 == 0 {
			words = words[1:]
		}
		pos -= 10
		write10Digits((*[10]byte)(buf[pos:pos+10]), rem)
	}
	for pos < len(buf) && buf[pos] == Alphabet[0] {
		pos++
	}
	return pos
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
	if zeros == len(src) {
		origLen := len(dst)
		newLen := origLen + zeros
		if cap(dst) < newLen {
			grown := make([]byte, newLen)
			copy(grown, dst)
			dst = grown
		} else {
			dst = dst[:newLen]
		}
		out := dst[origLen:newLen]
		for i := range out {
			out[i] = Alphabet[0]
		}
		return dst
	}

	remBytes := src[zeros:]
	m := len(remBytes)
	numWords := (m + 7) >> 3

	// 64 uint64 words cover up to 512 non-zero bytes on the stack.
	var wStack [64]uint64
	var words []uint64
	if numWords <= len(wStack) {
		words = wStack[:numWords]
	} else {
		words = make([]uint64, numWords)
	}

	head := m & 7
	idx := 0
	wIdx := 0
	if head != 0 {
		var w uint64
		for i := 0; i < head; i++ {
			w = (w << 8) | uint64(remBytes[i])
		}
		words[0] = w
		idx = head
		wIdx = 1
	}
	for ; idx < m; idx += 8 {
		words[wIdx] = binary.BigEndian.Uint64(remBytes[idx : idx+8])
		wIdx++
	}

	maxDigits := (m*138)/100 + 11
	var outStack [720]byte
	if maxDigits <= len(outStack) {
		pos := encodeWordsBackwards(outStack[:], words)
		nDigits := len(outStack) - pos
		origLen := len(dst)
		newLen := origLen + zeros + nDigits
		if cap(dst) < newLen {
			grown := make([]byte, newLen)
			copy(grown, dst)
			dst = grown
		} else {
			dst = dst[:newLen]
		}
		zSlice := dst[origLen : origLen+zeros]
		for i := range zSlice {
			zSlice[i] = Alphabet[0]
		}
		copy(dst[origLen+zeros:newLen], outStack[pos:])
		return dst
	}

	// Large input (> ~512 non-zero bytes): format directly in dst's tail capacity.
	origLen := len(dst)
	need := origLen + zeros + maxDigits
	if cap(dst) < need {
		grown := make([]byte, need)
		copy(grown, dst)
		dst = grown
	} else {
		dst = dst[:need]
	}
	pos := encodeWordsBackwards(dst[:need], words)
	nDigits := need - pos
	zSlice := dst[origLen : origLen+zeros]
	for i := range zSlice {
		zSlice[i] = Alphabet[0]
	}
	copy(dst[origLen+zeros:origLen+zeros+nDigits], dst[pos:need])
	return dst[:origLen+zeros+nDigits]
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
	if len(s) == 0 {
		return dst, nil
	}

	// Validate all characters upfront, reporting the exact first invalid index.
	idx := 0
	for ; idx+8 <= len(s); idx += 8 {
		v0 := decodeTable[s[idx]]
		v1 := decodeTable[s[idx+1]]
		v2 := decodeTable[s[idx+2]]
		v3 := decodeTable[s[idx+3]]
		v4 := decodeTable[s[idx+4]]
		v5 := decodeTable[s[idx+5]]
		v6 := decodeTable[s[idx+6]]
		v7 := decodeTable[s[idx+7]]
		if (v0 | v1 | v2 | v3 | v4 | v5 | v6 | v7) < 0 {
			for j := idx; j < idx+8; j++ {
				if decodeTable[s[j]] < 0 {
					return dst, InvalidCharacterError{Char: s[j], Index: j}
				}
			}
		}
	}
	for ; idx < len(s); idx++ {
		if decodeTable[s[idx]] < 0 {
			return dst, InvalidCharacterError{Char: s[idx], Index: idx}
		}
	}

	zeros := 0
	for zeros < len(s) && s[zeros] == Alphabet[0] {
		zeros++
	}
	if zeros == len(s) {
		origLen := len(dst)
		newLen := origLen + zeros
		if cap(dst) < newLen {
			grown := make([]byte, newLen)
			copy(grown, dst)
			dst = grown
		} else {
			dst = dst[:newLen]
		}
		clear(dst[origLen:newLen])
		return dst, nil
	}

	body := s[zeros:]
	maxLimbs := (len(body)*6)/64 + 1

	// 68 uint64 limbs cover up to 725 non-zero base58 chars (>512 decoded bytes) on stack.
	var limbStack [68]uint64
	var limbs []uint64
	if maxLimbs <= len(limbStack) {
		limbs = limbStack[:maxLimbs]
	} else {
		limbs = make([]uint64, maxLimbs)
	}

	head := len(body) % 10
	pos := 0
	if head != 0 {
		var first uint64
		for i := 0; i < head; i++ {
			first = first*58 + uint64(uint8(decodeTable[body[i]]))
		}
		limbs[0] = first
		pos = head
	} else {
		limbs[0] = parse10Base58(body[:10])
		pos = 10
	}
	nLimbs := 1

	for ; pos+40 <= len(body); pos += 40 {
		carry0 := parse10Base58(body[pos : pos+10])
		carry1 := parse10Base58(body[pos+10 : pos+20])
		carry2 := parse10Base58(body[pos+20 : pos+30])
		carry3 := parse10Base58(body[pos+30 : pos+40])

		for j := 0; j < nLimbs; j++ {
			var hi, lo, c uint64
			hi, lo = bits.Mul64(limbs[j], radix58_10)
			lo, c = bits.Add64(lo, carry0, 0)
			carry0 = hi + c

			hi, lo = bits.Mul64(lo, radix58_10)
			lo, c = bits.Add64(lo, carry1, 0)
			carry1 = hi + c

			hi, lo = bits.Mul64(lo, radix58_10)
			lo, c = bits.Add64(lo, carry2, 0)
			carry2 = hi + c

			hi, lo = bits.Mul64(lo, radix58_10)
			lo, c = bits.Add64(lo, carry3, 0)
			carry3 = hi + c

			limbs[j] = lo
		}

		tEnd := nLimbs
		if carry0 != 0 {
			limbs[tEnd] = carry0
			tEnd++
		}
		for j := nLimbs; j < tEnd; j++ {
			hi, lo := bits.Mul64(limbs[j], radix58_10)
			var c uint64
			limbs[j], c = bits.Add64(lo, carry1, 0)
			carry1 = hi + c
		}
		if carry1 != 0 {
			limbs[tEnd] = carry1
			tEnd++
		}
		for j := nLimbs; j < tEnd; j++ {
			hi, lo := bits.Mul64(limbs[j], radix58_10)
			var c uint64
			limbs[j], c = bits.Add64(lo, carry2, 0)
			carry2 = hi + c
		}
		if carry2 != 0 {
			limbs[tEnd] = carry2
			tEnd++
		}
		for j := nLimbs; j < tEnd; j++ {
			hi, lo := bits.Mul64(limbs[j], radix58_10)
			var c uint64
			limbs[j], c = bits.Add64(lo, carry3, 0)
			carry3 = hi + c
		}
		if carry3 != 0 {
			limbs[tEnd] = carry3
			tEnd++
		}
		nLimbs = tEnd
	}

	for ; pos < len(body); pos += 10 {
		carry := parse10Base58(body[pos : pos+10])
		for j := 0; j < nLimbs; j++ {
			hi, lo := bits.Mul64(limbs[j], radix58_10)
			var cOut uint64
			lo, cOut = bits.Add64(lo, carry, 0)
			limbs[j] = lo
			carry = hi + cOut
		}
		if carry != 0 {
			limbs[nLimbs] = carry
			nLimbs++
		}
	}

	top := limbs[nLimbs-1]
	topBytes := (64 - bits.LeadingZeros64(top) + 7) >> 3
	totalOut := zeros + topBytes + (nLimbs-1)*8

	origLen := len(dst)
	newLen := origLen + totalOut
	if cap(dst) < newLen {
		grown := make([]byte, newLen)
		copy(grown, dst)
		dst = grown
	} else {
		dst = dst[:newLen]
	}

	out := dst[origLen:newLen]
	clear(out[:zeros])
	posOut := zeros
	for b := topBytes - 1; b >= 0; b-- {
		out[posOut] = byte(top >> (uint(b) * 8))
		posOut++
	}
	for j := nLimbs - 2; j >= 0; j-- {
		binary.BigEndian.PutUint64(out[posOut:posOut+8], limbs[j])
		posOut += 8
	}
	return dst, nil
}

func parse10Base58(c string) uint64 {
	_ = c[9]
	hi := uint64(uint8(decodeTable[c[0]]))*d584 +
		uint64(uint8(decodeTable[c[1]]))*d583 +
		uint64(uint8(decodeTable[c[2]]))*d582 +
		uint64(uint8(decodeTable[c[3]]))*d581 +
		uint64(uint8(decodeTable[c[4]]))
	lo := uint64(uint8(decodeTable[c[5]]))*d584 +
		uint64(uint8(decodeTable[c[6]]))*d583 +
		uint64(uint8(decodeTable[c[7]]))*d582 +
		uint64(uint8(decodeTable[c[8]]))*d581 +
		uint64(uint8(decodeTable[c[9]]))
	return hi*radixB + lo
}
