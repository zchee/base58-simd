// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

//go:build arm64 && goexperiment.simd

package base58

import (
	"encoding/binary"
	"math/bits"
	"simd/archsimd"
)

type neonConstData struct {
	alpha        [4][16]byte      // +0
	decT         [4][16]byte      // +64
	iota16       [16]byte         // +128
	iota16Plus16 [16]byte         // +144
	digitsMagic  [4]uint32        // +160
	digitsDiv    [4]uint32        // +176
	vec49B       [16]byte         // +192
	vec65B       [16]byte         // +208
	vecOnes0     [16]byte         // +224
	vecOnes1     [16]byte         // +240
	vec58B       [16]byte         // +256
	vec58H       [8]uint16        // +272
	encPerm0     [16]byte         // +288
	encPerm1     [16]byte         // +304
	enc32Perm2   [16]byte         // +320
	enc64Perm2   [16]byte         // +336
	enc64Perm3   [16]byte         // +352
	enc64Perm4   [16]byte         // +368
	decOff3      [3][16]byte      // +384
	decOff7      [3][16]byte      // +432
	decOff6      [3][16]byte      // +480
	decOff10     [3][16]byte      // +528
	decOff14     [3][16]byte      // +576
	decOff2      [3][16]byte      // +624
	enc32        [7][2][4]uint32  // +672
	dec32        [7][2][4]uint32  // +896
	enc64        [15][4][4]uint32 // +1120
	enc64Col16   [16]uint32       // +2080
	dec64        [16][4][4]uint32 // +2144
}

var neonConst neonConstData

func makeDecPackPerm(off byte) (out [3][16]byte) {
	// Even: [g0.d0..g3.d0, g0.d2..g3.d2] in low 8 bytes; 0x80 elsewhere.
	for i := range out[0] {
		out[0][i] = 0x80
	}
	for g := byte(0); g < 4; g++ {
		out[0][g] = off + 5*g
		out[0][4+g] = off + 5*g + 2
	}
	// Odd: [g0.d1..g3.d1, g0.d3..g3.d3] zero-extended to uint16 lanes (.H8).
	for i := range out[1] {
		out[1][i] = 0x80
	}
	for g := byte(0); g < 4; g++ {
		out[1][2*g] = off + 5*g + 1
		out[1][8+2*g] = off + 5*g + 3
	}
	// D4: [g0.d4..g3.d4] zero-extended to uint32 lanes (.S4).
	for i := range out[2] {
		out[2][i] = 0x80
	}
	for g := byte(0); g < 4; g++ {
		out[2][4*g] = off + 5*g + 4
	}
	return out
}

func init() {
	for i := 0; i < len(Alphabet); i++ {
		neonConst.alpha[i/16][i%16] = Alphabet[i]
	}
	for u := 0; u < 64; u++ {
		v := decodeTable[0x31+u]
		if v < 0 {
			neonConst.decT[u/16][u%16] = 0xff
		} else {
			neonConst.decT[u/16][u%16] = byte(v)
		}
	}
	for i := 0; i < 16; i++ {
		neonConst.iota16[i] = byte(i)
		neonConst.iota16Plus16[i] = byte(16 + i)
		neonConst.vec49B[i] = 0x31
		neonConst.vec65B[i] = 0x41
		neonConst.vecOnes0[i] = '1'
		neonConst.vecOnes1[i] = '1'
		neonConst.vec58B[i] = 58
	}
	for i := 0; i < 8; i++ {
		neonConst.vec58H[i] = 58
	}
	neonConst.digitsMagic = [4]uint32{
		magicM4,
		magicM3,
		magicM2 << 1,
		magicM1 << 16,
	}
	neonConst.digitsDiv = [4]uint32{d584, d583, d582, d581}

	neonConst.encPerm0 = [16]byte{0, 1, 2, 3, 16, 4, 5, 6, 7, 20, 8, 9, 10, 11, 24, 12}
	neonConst.encPerm1 = [16]byte{13, 14, 15, 28, 32, 33, 34, 35, 48, 36, 37, 38, 39, 52, 40, 41}
	neonConst.enc32Perm2 = [16]byte{10, 11, 24, 12, 13, 14, 15, 28, 32, 33, 34, 35, 36, 37, 38, 39}
	neonConst.enc64Perm2 = [16]byte{10, 11, 24, 12, 13, 14, 15, 28, 32, 33, 34, 35, 48, 36, 37, 38}
	neonConst.enc64Perm3 = [16]byte{7, 20, 8, 9, 10, 11, 24, 12, 13, 14, 15, 28, 32, 33, 34, 35}
	neonConst.enc64Perm4 = [16]byte{16, 4, 5, 6, 7, 20, 8, 9, 10, 11, 24, 12, 13, 14, 15, 28}

	neonConst.decOff3 = makeDecPackPerm(3)
	neonConst.decOff7 = makeDecPackPerm(7)
	neonConst.decOff6 = makeDecPackPerm(6)
	neonConst.decOff10 = makeDecPackPerm(10)
	neonConst.decOff14 = makeDecPackPerm(14)
	neonConst.decOff2 = makeDecPackPerm(2)

	for r := 0; r < 7; r++ {
		copy(neonConst.enc32[r][0][:], encTable32[r][0:4])
		copy(neonConst.enc32[r][1][:], encTable32[r][4:8])
		copy(neonConst.dec32[r][0][:], decTable32[r][0:4])
		copy(neonConst.dec32[r][1][:], decTable32[r][4:8])
	}
	for r := 0; r < 15; r++ {
		for c := 0; c < 4; c++ {
			copy(neonConst.enc64[r][c][:], encTable64[r][4*c:4*c+4])
		}
	}
	for r := 0; r < 16; r++ {
		neonConst.enc64Col16[r] = encTable64[r][16]
		for c := 0; c < 4; c++ {
			copy(neonConst.dec64[r][c][:], decTable64[r][4*c:4*c+4])
		}
	}

	encode32Impl = encode32NEON
	appendEncode32Impl = appendEncode32NEON
	encode64Impl = encode64NEON
	appendEncode64Impl = appendEncode64NEON
	decode32Impl = decode32NEON
	decode64Impl = decode64NEON
	activeBackend = "neon"
}

//go:noescape
func encode32NEONAsm(dst *byte, src *[32]byte) int

//go:noescape
func encode64NEONAsm(dst *byte, src *[64]byte) int

//go:noescape
func decode32NEONAsm(out *[32]byte, s string) int

//go:noescape
func decode64NEONAsm(out *[64]byte, s string) int

func encode32NEON(src *[32]byte) string {
	var buf [48]byte
	n := encode32NEONAsm(&buf[0], src)
	return string(buf[:n])
}

func appendEncode32NEON(dst []byte, src *[32]byte) []byte {
	n := len(dst)
	if cap(dst)-n >= MaxEncodedLen32 {
		ext := dst[:n+MaxEncodedLen32]
		written := encode32NEONAsm(&ext[n], src)
		return dst[:n+written]
	}
	var buf [48]byte
	written := encode32NEONAsm(&buf[0], src)
	return append(dst, buf[:written]...)
}

func encode64NEON(src *[64]byte) string {
	var buf [96]byte
	n := encode64NEONAsm(&buf[0], src)
	return string(buf[:n])
}

func appendEncode64NEON(dst []byte, src *[64]byte) []byte {
	n := len(dst)
	if cap(dst)-n >= MaxEncodedLen64 {
		ext := dst[:n+MaxEncodedLen64]
		written := encode64NEONAsm(&ext[n], src)
		return dst[:n+written]
	}
	var buf [96]byte
	written := encode64NEONAsm(&buf[0], src)
	return append(dst, buf[:written]...)
}

func decode32NEON(s string) ([32]byte, error) {
	var out [32]byte
	rc := decode32NEONAsm(&out, s)
	if rc == 0 {
		return out, nil
	}
	return decode32NEONError(s, rc)
}

//go:noinline
func decode32NEONError(s string, rc int) ([32]byte, error) {
	var zero [32]byte
	switch rc {
	case 1:
		return zero, ErrInvalidLength
	case 2:
		return zero, ErrOverflow
	default:
		for i := 0; i < len(s); i++ {
			if decodeTable[s[i]] < 0 {
				return zero, InvalidCharacterError{Char: s[i], Index: i}
			}
		}
		return zero, ErrInvalidLength
	}
}

func decode64NEON(s string) ([64]byte, error) {
	var out [64]byte
	rc := decode64NEONAsm(&out, s)
	if rc == 0 {
		return out, nil
	}
	return decode64NEONError(s, rc)
}

//go:noinline
func decode64NEONError(s string, rc int) ([64]byte, error) {
	var zero [64]byte
	switch rc {
	case 1:
		return zero, ErrInvalidLength
	case 2:
		return zero, ErrOverflow
	default:
		for i := 0; i < len(s); i++ {
			if decodeTable[s[i]] < 0 {
				return zero, InvalidCharacterError{Char: s[i], Index: i}
			}
		}
		return zero, ErrInvalidLength
	}
}

var (
	alphaVec0 = archsimd.LoadUint8x16Array(&[16]byte{'1', '2', '3', '4', '5', '6', '7', '8', '9', 'A', 'B', 'C', 'D', 'E', 'F', 'G'})
	alphaVec1 = archsimd.LoadUint8x16Array(&[16]byte{'H', 'J', 'K', 'L', 'M', 'N', 'P', 'Q', 'R', 'S', 'T', 'U', 'V', 'W', 'X', 'Y'})
	alphaVec2 = archsimd.LoadUint8x16Array(&[16]byte{'Z', 'a', 'b', 'c', 'd', 'e', 'f', 'g', 'h', 'i', 'j', 'k', 'm', 'n', 'o', 'p'})
	alphaVec3 = archsimd.LoadUint8x16Array(&[16]byte{'q', 'r', 's', 't', 'u', 'v', 'w', 'x', 'y', 'z', 0, 0, 0, 0, 0, 0})

	// Decoded values for ASCII 0x30..0x7F split into five 16-byte chunks (0xFF = invalid).
	decChunk30 = archsimd.LoadUint8x16Array(&[16]byte{0xff, 0, 1, 2, 3, 4, 5, 6, 7, 8, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})
	decChunk40 = archsimd.LoadUint8x16Array(&[16]byte{0xff, 9, 10, 11, 12, 13, 14, 15, 16, 0xff, 17, 18, 19, 20, 21, 0xff})
	decChunk50 = archsimd.LoadUint8x16Array(&[16]byte{22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, 0xff, 0xff, 0xff, 0xff, 0xff})
	decChunk60 = archsimd.LoadUint8x16Array(&[16]byte{0xff, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, 0xff, 44, 45, 46})
	decChunk70 = archsimd.LoadUint8x16Array(&[16]byte{47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, 0xff, 0xff, 0xff, 0xff, 0xff})
)

// mac32ArchSIMD computes base-58^5 limb accumulators I[0..8] for a 32-byte value
// using Go's experimental simd/archsimd NEON widening multiply-accumulate,
// keeping Uint64x2 accumulators in registers and exploiting encTable32's upper-triangular zeros.
func mac32ArchSIMD(words *[8]uint32) (I [9]uint64) {
	w0 := archsimd.BroadcastUint32x4(words[0])
	r0a := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[0][0:4]))
	r0b := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[0][4:8]))
	acc01 := w0.MulWiden(r0a)
	acc23 := w0.MulWiden(r0a.HiToLo())
	acc45 := w0.MulWiden(r0b)
	acc67 := w0.MulWiden(r0b.HiToLo())

	w1 := archsimd.BroadcastUint32x4(words[1])
	r1a := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[1][0:4]))
	r1b := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[1][4:8]))
	acc01 = acc01.Add(w1.MulWiden(r1a))
	acc23 = acc23.Add(w1.MulWiden(r1a.HiToLo()))
	acc45 = acc45.Add(w1.MulWiden(r1b))
	acc67 = acc67.Add(w1.MulWiden(r1b.HiToLo()))

	w2 := archsimd.BroadcastUint32x4(words[2])
	r2a := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[2][2:6]))
	r2b := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[2][4:8]))
	acc23 = acc23.Add(w2.MulWiden(r2a))
	acc45 = acc45.Add(w2.MulWiden(r2b))
	acc67 = acc67.Add(w2.MulWiden(r2b.HiToLo()))

	w3 := archsimd.BroadcastUint32x4(words[3])
	r3a := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[3][2:6]))
	r3b := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[3][4:8]))
	acc23 = acc23.Add(w3.MulWiden(r3a))
	acc45 = acc45.Add(w3.MulWiden(r3b))
	acc67 = acc67.Add(w3.MulWiden(r3b.HiToLo()))

	w4 := archsimd.BroadcastUint32x4(words[4])
	r4b := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[4][4:8]))
	acc45 = acc45.Add(w4.MulWiden(r4b))
	acc67 = acc67.Add(w4.MulWiden(r4b.HiToLo()))

	w5 := archsimd.BroadcastUint32x4(words[5])
	r5b := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[5][4:8]))
	acc45 = acc45.Add(w5.MulWiden(r5b))
	acc67 = acc67.Add(w5.MulWiden(r5b.HiToLo()))

	w6 := archsimd.BroadcastUint32x4(words[6])
	r6b := archsimd.LoadUint32x4Array((*[4]uint32)(encTable32[6][4:8]))
	acc67 = acc67.Add(w6.MulWiden(r6b.HiToLo()))

	acc01.StoreArray((*[2]uint64)(I[1:3]))
	acc23.StoreArray((*[2]uint64)(I[3:5]))
	acc45.StoreArray((*[2]uint64)(I[5:7]))
	acc67.StoreArray((*[2]uint64)(I[7:9]))
	I[8] += uint64(words[7])
	return I
}

func digitsToASCII16ArchSIMD(d archsimd.Uint8x16) archsimd.Uint8x16 {
	a0 := alphaVec0.LookupOrZero(d)
	a1 := alphaVec1.LookupOrZero(d.Sub(archsimd.BroadcastUint8x16(16)))
	a2 := alphaVec2.LookupOrZero(d.Sub(archsimd.BroadcastUint8x16(32)))
	a3 := alphaVec3.LookupOrZero(d.Sub(archsimd.BroadcastUint8x16(48)))
	return a0.Or(a1).Or(a2).Or(a3)
}

func asciiToDigits16ArchSIMD(c archsimd.Uint8x16) archsimd.Uint8x16 {
	one := archsimd.BroadcastUint8x16(1)
	t30 := decChunk30.Add(one).LookupOrZero(c.Sub(archsimd.BroadcastUint8x16(0x30)))
	t40 := decChunk40.Add(one).LookupOrZero(c.Sub(archsimd.BroadcastUint8x16(0x40)))
	t50 := decChunk50.Add(one).LookupOrZero(c.Sub(archsimd.BroadcastUint8x16(0x50)))
	t60 := decChunk60.Add(one).LookupOrZero(c.Sub(archsimd.BroadcastUint8x16(0x60)))
	t70 := decChunk70.Add(one).LookupOrZero(c.Sub(archsimd.BroadcastUint8x16(0x70)))
	return t30.Or(t40).Or(t50).Or(t60).Or(t70).Sub(one)
}

func countLeadingZeroBytes32Fast(src *[32]byte) int {
	u0 := binary.BigEndian.Uint64(src[0:8])
	if u0 != 0 {
		return bits.LeadingZeros64(u0) >> 3
	}
	u1 := binary.BigEndian.Uint64(src[8:16])
	if u1 != 0 {
		return 8 + (bits.LeadingZeros64(u1) >> 3)
	}
	u2 := binary.BigEndian.Uint64(src[16:24])
	if u2 != 0 {
		return 16 + (bits.LeadingZeros64(u2) >> 3)
	}
	u3 := binary.BigEndian.Uint64(src[24:32])
	return 24 + (bits.LeadingZeros64(u3) >> 3)
}

func encode32ArchSIMDCore(src *[32]byte, buf *[48]byte) int {
	inZeros := countLeadingZeroBytes32Fast(src)
	w := words32(src)
	I := mac32ArchSIMD(&w)
	for k := 8; k >= 1; k-- {
		q := I[k] / radixB
		I[k] -= q * radixB
		I[k-1] += q
	}
	var raw [48]byte
	for i := 0; i < 9; i++ {
		limbDigits((*[5]byte)(raw[5*i:]), uint32(I[i]))
	}
	raw[45] = 1

	rawZeros := 0
	for raw[rawZeros] == 0 {
		rawZeros++
	}
	skip := rawZeros - inZeros

	d0 := archsimd.LoadUint8x16Array((*[16]byte)(raw[0:16]))
	d1 := archsimd.LoadUint8x16Array((*[16]byte)(raw[16:32]))
	d2 := archsimd.LoadUint8x16Array((*[16]byte)(raw[32:48]))
	digitsToASCII16ArchSIMD(d0).StoreArray((*[16]byte)(buf[0:16]))
	digitsToASCII16ArchSIMD(d1).StoreArray((*[16]byte)(buf[16:32]))
	digitsToASCII16ArchSIMD(d2).StoreArray((*[16]byte)(buf[32:48]))
	return skip
}

func encode32ArchSIMD(src *[32]byte) string {
	var buf [48]byte
	skip := encode32ArchSIMDCore(src, &buf)
	return string(buf[skip:45])
}

func appendEncode32ArchSIMD(dst []byte, src *[32]byte) []byte {
	var buf [48]byte
	skip := encode32ArchSIMDCore(src, &buf)
	return append(dst, buf[skip:45]...)
}

func mac64ArchSIMD(words *[16]uint32) (I [18]uint64) {
	var acc0, acc1, acc2, acc3, acc4, acc5, acc6, acc7 archsimd.Uint64x2
	var col16 uint64

	for pass := 0; pass < 2; pass++ {
		base := pass * 8
		for i := base; i < base+8; i++ {
			wi := words[i]
			if wi == 0 {
				continue
			}
			wv := archsimd.BroadcastUint32x4(wi)
			row := &encTable64[i]
			if i <= 4 {
				r0 := archsimd.LoadUint32x4Array((*[4]uint32)(row[0:4]))
				acc0 = acc0.Add(wv.MulWiden(r0))
				acc1 = acc1.Add(wv.MulWiden(r0.HiToLo()))
			}
			if i <= 7 {
				r1 := archsimd.LoadUint32x4Array((*[4]uint32)(row[4:8]))
				acc2 = acc2.Add(wv.MulWiden(r1))
				acc3 = acc3.Add(wv.MulWiden(r1.HiToLo()))
			}
			if i <= 11 {
				r2 := archsimd.LoadUint32x4Array((*[4]uint32)(row[8:12]))
				acc4 = acc4.Add(wv.MulWiden(r2))
				acc5 = acc5.Add(wv.MulWiden(r2.HiToLo()))
			}
			r3 := archsimd.LoadUint32x4Array((*[4]uint32)(row[12:16]))
			acc6 = acc6.Add(wv.MulWiden(r3))
			acc7 = acc7.Add(wv.MulWiden(r3.HiToLo()))
			col16 += uint64(wi) * uint64(row[16])
		}
		var tmp [2]uint64
		acc7.StoreArray(&tmp)
		q := tmp[1] / radixB
		tmp[1] -= q * radixB
		tmp[0] += q
		acc7 = archsimd.LoadUint64x2Array(&tmp)
	}

	acc0.StoreArray((*[2]uint64)(I[1:3]))
	acc1.StoreArray((*[2]uint64)(I[3:5]))
	acc2.StoreArray((*[2]uint64)(I[5:7]))
	acc3.StoreArray((*[2]uint64)(I[7:9]))
	acc4.StoreArray((*[2]uint64)(I[9:11]))
	acc5.StoreArray((*[2]uint64)(I[11:13]))
	acc6.StoreArray((*[2]uint64)(I[13:15]))
	acc7.StoreArray((*[2]uint64)(I[15:17]))
	I[17] = col16
	return I
}

func encode64ArchSIMDCore(src *[64]byte, buf *[96]byte) int {
	inZeros := countLeadingZeroBytes64(src)
	w := words64(src)
	I := mac64ArchSIMD(&w)
	for k := 17; k >= 1; k-- {
		q := I[k] / radixB
		I[k] -= q * radixB
		I[k-1] += q
	}
	var raw [96]byte
	for i := 0; i < 18; i++ {
		limbDigits((*[5]byte)(raw[5*i:]), uint32(I[i]))
	}
	raw[90] = 1
	rawZeros := 0
	for raw[rawZeros] == 0 {
		rawZeros++
	}
	skip := rawZeros - inZeros
	for blk := 0; blk < 6; blk++ {
		d := archsimd.LoadUint8x16Array((*[16]byte)(raw[16*blk:]))
		digitsToASCII16ArchSIMD(d).StoreArray((*[16]byte)(buf[16*blk:]))
	}
	return skip
}

func encode64ArchSIMD(src *[64]byte) string {
	var buf [96]byte
	skip := encode64ArchSIMDCore(src, &buf)
	return string(buf[skip:90])
}

func appendEncode64ArchSIMD(dst []byte, src *[64]byte) []byte {
	var buf [96]byte
	skip := encode64ArchSIMDCore(src, &buf)
	return append(dst, buf[skip:90]...)
}

func decode32ArchSIMD(s string) ([32]byte, error) {
	var out [32]byte
	n := len(s)
	if n < MinEncodedLen32 || n > MaxEncodedLen32 {
		return out, ErrInvalidLength
	}
	var ascii [48]byte
	for i := 0; i < 48-n; i++ {
		ascii[i] = '1'
	}
	copy(ascii[48-n:], s)

	d0 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[0:16])))
	d1 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[16:32])))
	d2 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[32:48])))
	if d0.Max(d1).Max(d2).ReduceMax() >= 58 {
		for i := 0; i < n; i++ {
			if decodeTable[s[i]] < 0 {
				return out, InvalidCharacterError{Char: s[i], Index: i}
			}
		}
	}

	zeros := 0
	for zeros < n && s[zeros] == '1' {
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

	var decBuf [48]byte
	d0.StoreArray((*[16]byte)(decBuf[0:16]))
	d1.StoreArray((*[16]byte)(decBuf[16:32]))
	d2.StoreArray((*[16]byte)(decBuf[32:48]))
	digits := decBuf[3:48]

	var limbs [9]uint32
	for i := 0; i < 9; i++ {
		d := digits[5*i : 5*i+5 : 5*i+5]
		limbs[i] = (((uint32(d[0])*58+uint32(d[1]))*58+uint32(d[2]))*58+uint32(d[3]))*58 + uint32(d[4])
	}

	l0 := archsimd.BroadcastUint32x4(limbs[0])
	t0a := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[0][0:4]))
	t0b := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[0][4:8]))
	acc01 := l0.MulWiden(t0a)
	acc23 := l0.MulWiden(t0a.HiToLo())
	acc45 := l0.MulWiden(t0b)
	acc67 := l0.MulWiden(t0b.HiToLo())

	l1 := archsimd.BroadcastUint32x4(limbs[1])
	t1a := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[1][0:4]))
	t1b := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[1][4:8]))
	acc01 = acc01.Add(l1.MulWiden(t1a))
	acc23 = acc23.Add(l1.MulWiden(t1a.HiToLo()))
	acc45 = acc45.Add(l1.MulWiden(t1b))
	acc67 = acc67.Add(l1.MulWiden(t1b.HiToLo()))

	l2 := archsimd.BroadcastUint32x4(limbs[2])
	t2a := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[2][2:6]))
	t2b := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[2][4:8]))
	acc23 = acc23.Add(l2.MulWiden(t2a))
	acc45 = acc45.Add(l2.MulWiden(t2b))
	acc67 = acc67.Add(l2.MulWiden(t2b.HiToLo()))

	l3 := archsimd.BroadcastUint32x4(limbs[3])
	t3a := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[3][2:6]))
	t3b := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[3][4:8]))
	acc23 = acc23.Add(l3.MulWiden(t3a))
	acc45 = acc45.Add(l3.MulWiden(t3b))
	acc67 = acc67.Add(l3.MulWiden(t3b.HiToLo()))

	l4 := archsimd.BroadcastUint32x4(limbs[4])
	t4b := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[4][4:8]))
	acc45 = acc45.Add(l4.MulWiden(t4b))
	acc67 = acc67.Add(l4.MulWiden(t4b.HiToLo()))

	l5 := archsimd.BroadcastUint32x4(limbs[5])
	t5b := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[5][4:8]))
	acc45 = acc45.Add(l5.MulWiden(t5b))
	acc67 = acc67.Add(l5.MulWiden(t5b.HiToLo()))

	l6 := archsimd.BroadcastUint32x4(limbs[6])
	t6b := archsimd.LoadUint32x4Array((*[4]uint32)(decTable32[6][4:8]))
	acc67 = acc67.Add(l6.MulWiden(t6b.HiToLo()))

	var acc [8]uint64
	acc01.StoreArray((*[2]uint64)(acc[0:2]))
	acc23.StoreArray((*[2]uint64)(acc[2:4]))
	acc45.StoreArray((*[2]uint64)(acc[4:6]))
	acc67.StoreArray((*[2]uint64)(acc[6:8]))
	acc[7] += uint64(limbs[7])*radixB + uint64(limbs[8])

	for j := 7; j >= 1; j-- {
		acc[j-1] += acc[j] >> 32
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

func decode64ArchSIMD(s string) ([64]byte, error) {
	var out [64]byte
	n := len(s)
	if n < MinEncodedLen64 || n > MaxEncodedLen64 {
		return out, ErrInvalidLength
	}
	var ascii [96]byte
	for i := 0; i < 96-n; i++ {
		ascii[i] = '1'
	}
	copy(ascii[96-n:], s)

	d0 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[0:16])))
	d1 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[16:32])))
	d2 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[32:48])))
	d3 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[48:64])))
	d4 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[64:80])))
	d5 := asciiToDigits16ArchSIMD(archsimd.LoadUint8x16Array((*[16]byte)(ascii[80:96])))
	if d0.Max(d1).Max(d2).Max(d3).Max(d4).Max(d5).ReduceMax() >= 58 {
		for i := 0; i < n; i++ {
			if decodeTable[s[i]] < 0 {
				return out, InvalidCharacterError{Char: s[i], Index: i}
			}
		}
	}

	zeros := 0
	for zeros < n && s[zeros] == '1' {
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

	var decBuf [96]byte
	d0.StoreArray((*[16]byte)(decBuf[0:16]))
	d1.StoreArray((*[16]byte)(decBuf[16:32]))
	d2.StoreArray((*[16]byte)(decBuf[32:48]))
	d3.StoreArray((*[16]byte)(decBuf[48:64]))
	d4.StoreArray((*[16]byte)(decBuf[64:80]))
	d5.StoreArray((*[16]byte)(decBuf[80:96]))
	digits := decBuf[6:96]

	var limbs [18]uint32
	for i := 0; i < 18; i++ {
		d := digits[5*i : 5*i+5 : 5*i+5]
		limbs[i] = (((uint32(d[0])*58+uint32(d[1]))*58+uint32(d[2]))*58+uint32(d[3]))*58 + uint32(d[4])
	}

	var acc0, acc1, acc2, acc3, acc4, acc5, acc6, acc7 archsimd.Uint64x2
	for i := 0; i < 16; i++ {
		li := limbs[i]
		if li == 0 {
			continue
		}
		lv := archsimd.BroadcastUint32x4(li)
		row := &decTable64[i]
		if i <= 3 {
			r0 := archsimd.LoadUint32x4Array((*[4]uint32)(row[0:4]))
			acc0 = acc0.Add(lv.MulWiden(r0))
			acc1 = acc1.Add(lv.MulWiden(r0.HiToLo()))
		}
		if i <= 8 {
			r1 := archsimd.LoadUint32x4Array((*[4]uint32)(row[4:8]))
			acc2 = acc2.Add(lv.MulWiden(r1))
			acc3 = acc3.Add(lv.MulWiden(r1.HiToLo()))
		}
		if i <= 12 {
			r2 := archsimd.LoadUint32x4Array((*[4]uint32)(row[8:12]))
			acc4 = acc4.Add(lv.MulWiden(r2))
			acc5 = acc5.Add(lv.MulWiden(r2.HiToLo()))
		}
		r3 := archsimd.LoadUint32x4Array((*[4]uint32)(row[12:16]))
		acc6 = acc6.Add(lv.MulWiden(r3))
		acc7 = acc7.Add(lv.MulWiden(r3.HiToLo()))
	}

	var acc [16]uint64
	acc0.StoreArray((*[2]uint64)(acc[0:2]))
	acc1.StoreArray((*[2]uint64)(acc[2:4]))
	acc2.StoreArray((*[2]uint64)(acc[4:6]))
	acc3.StoreArray((*[2]uint64)(acc[6:8]))
	acc4.StoreArray((*[2]uint64)(acc[8:10]))
	acc5.StoreArray((*[2]uint64)(acc[10:12]))
	acc6.StoreArray((*[2]uint64)(acc[12:14]))
	acc7.StoreArray((*[2]uint64)(acc[14:16]))
	acc[15] += uint64(limbs[16])*radixB + uint64(limbs[17])

	for j := 15; j >= 1; j-- {
		acc[j-1] += acc[j] >> 32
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
