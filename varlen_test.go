// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/big"
	"math/rand"
	"testing"
)

func TestVarLenZeroAllocs(t *testing.T) {
	for _, size := range []int{16, 32, 64, 128, 256, 512} {
		src := make([]byte, size)
		for i := range src {
			src[i] = byte(i*31 + 7)
		}
		enc := Encode(src)
		encDst := make([]byte, 0, size*2+16)
		decDst := make([]byte, 0, size+16)

		allocsEnc := testing.AllocsPerRun(100, func() {
			encDst = AppendEncode(encDst[:0], src)
		})
		if allocsEnc != 0 {
			t.Errorf("AppendEncode(%dB) allocs = %v, want 0", size, allocsEnc)
		}

		allocsEncGen := testing.AllocsPerRun(100, func() {
			encDst = appendEncodeGeneral(encDst[:0], src)
		})
		if allocsEncGen != 0 {
			t.Errorf("appendEncodeGeneral(%dB) allocs = %v, want 0", size, allocsEncGen)
		}

		allocsDec := testing.AllocsPerRun(100, func() {
			var err error
			decDst, err = AppendDecode(decDst[:0], enc)
			if err != nil {
				t.Fatal(err)
			}
		})
		if allocsDec != 0 {
			t.Errorf("AppendDecode(%dB) allocs = %v, want 0", size, allocsDec)
		}
	}
}

func TestVarLenPartialWordBoundaries(t *testing.T) {
	rng := rand.New(rand.NewSource(101))
	for n := 1; n <= 15; n++ {
		patterns := [][]byte{
			make([]byte, n), // all zeros
			bytes.Repeat([]byte{0xff}, n),
			bytes.Repeat([]byte{0x80}, n),
			bytes.Repeat([]byte{0x01}, n),
		}
		// Single non-zero byte at each position.
		for pos := 0; pos < n; pos++ {
			b := make([]byte, n)
			b[pos] = 1
			patterns = append(patterns, b)
			bMax := make([]byte, n)
			bMax[pos] = 0xff
			patterns = append(patterns, bMax)
		}
		// Random samples per length.
		for k := 0; k < 10; k++ {
			b := make([]byte, n)
			rng.Read(b)
			patterns = append(patterns, b)
		}

		for _, src := range patterns {
			checkEncodeDecodeOracle(t, src)
		}
	}

	// Radix boundary values: 58^5, 58^10, 2^64-1, and neighbors.
	rad5 := big.NewInt(radixB)
	rad10 := new(big.Int).Mul(rad5, rad5)
	rad20 := new(big.Int).Mul(rad10, rad10)
	u64Max := new(big.Int).SetUint64(^uint64(0))
	for _, base := range []*big.Int{big.NewInt(1), big.NewInt(58), rad5, rad10, u64Max, rad20} {
		for delta := int64(-2); delta <= 2; delta++ {
			v := new(big.Int).Add(base, big.NewInt(delta))
			if v.Sign() < 0 {
				continue
			}
			raw := v.Bytes()
			checkEncodeDecodeOracle(t, raw)
			withZeros := append([]byte{0, 0, 0}, raw...)
			checkEncodeDecodeOracle(t, withZeros)
		}
	}

	// Explicit uint64 boundary buffer.
	var buf16 [16]byte
	binary.BigEndian.PutUint64(buf16[0:8], 430804206899405824) // 58^10
	binary.BigEndian.PutUint64(buf16[8:16], 0)
	checkEncodeDecodeOracle(t, buf16[:])
}

func TestDivRadix10MatchesBitsDiv64(t *testing.T) {
	rng := rand.New(rand.NewSource(999))
	hiCases := []uint64{
		0, 1, 2, 31, 32,
		radixB - 1, radixB, radixB + 1,
		radix58_10 / 2,
		radix58_10 - 2, radix58_10 - 1,
	}
	loCases := []uint64{
		0, 1, 2, 31, 32, 57, 58, 59,
		radixB - 1, radixB, radixB + 1,
		radix58_10 - 1, radix58_10, radix58_10 + 1,
		1<<59 - 1, 1 << 59, 1<<59 + 1,
		1<<63 - 1, 1 << 63,
		^uint64(0) - 1, ^uint64(0),
	}
	for _, hi := range hiCases {
		for _, lo := range loCases {
			gotQ, gotR := divRadix10(hi, lo)
			wantQ, wantR := div64Ref(hi, lo)
			if gotQ != wantQ || gotR != wantR {
				t.Fatalf("divRadix10(%#x, %#x) = (%#x, %#x), want (%#x, %#x)", hi, lo, gotQ, gotR, wantQ, wantR)
			}
		}
		// Exact multiples of radix58_10 ± 1 near hi.
		for _, delta := range []int64{-2, -1, 0, 1, 2} {
			u := new(big.Int).Lsh(new(big.Int).SetUint64(hi), 64)
			rem := new(big.Int).Mod(u, new(big.Int).SetUint64(radix58_10))
			loBase := radix58_10 - rem.Uint64()
			for k := uint64(0); k < 5; k++ {
				lo := loBase + k*radix58_10 + uint64(delta)
				gotQ, gotR := divRadix10(hi, lo)
				wantQ, wantR := div64Ref(hi, lo)
				if gotQ != wantQ || gotR != wantR {
					t.Fatalf("divRadix10(%#x, %#x) = (%#x, %#x), want (%#x, %#x)", hi, lo, gotQ, gotR, wantQ, wantR)
				}
			}
		}
	}
	for i := 0; i < 200000; i++ {
		hi := uint64(rng.Int63n(int64(radix58_10)))
		lo := rng.Uint64()
		gotQ, gotR := divRadix10(hi, lo)
		wantQ, wantR := div64Ref(hi, lo)
		if gotQ != wantQ || gotR != wantR {
			t.Fatalf("iter %d: divRadix10(%#x, %#x) = (%#x, %#x), want (%#x, %#x)", i, hi, lo, gotQ, gotR, wantQ, wantR)
		}
	}
}

func div64Ref(hi, lo uint64) (uint64, uint64) {
	u := new(big.Int).Lsh(new(big.Int).SetUint64(hi), 64)
	u.Or(u, new(big.Int).SetUint64(lo))
	q, r := new(big.Int).QuoRem(u, new(big.Int).SetUint64(radix58_10), new(big.Int))
	return q.Uint64(), r.Uint64()
}

func TestVarLenChars1To25(t *testing.T) {
	rng := rand.New(rand.NewSource(202))
	for n := 1; n <= 25; n++ {
		candidates := []string{
			string(bytes.Repeat([]byte{Alphabet[0]}, n)),  // all '1'
			string(bytes.Repeat([]byte{Alphabet[57]}, n)), // all 'z'
			string(bytes.Repeat([]byte{Alphabet[1]}, n)),  // all '2'
		}
		// Leading '1's followed by 'z's or '2's.
		for z := 1; z < n; z++ {
			b := make([]byte, n)
			for i := 0; i < z; i++ {
				b[i] = Alphabet[0]
			}
			for i := z; i < n; i++ {
				b[i] = Alphabet[57]
			}
			candidates = append(candidates, string(b))
		}
		for k := 0; k < 20; k++ {
			b := make([]byte, n)
			for i := range b {
				b[i] = Alphabet[rng.Intn(58)]
			}
			candidates = append(candidates, string(b))
		}

		for _, s := range candidates {
			want, err := referenceDecode(s)
			if err != nil {
				t.Fatalf("referenceDecode(%q) unexpected err: %v", s, err)
			}
			got, err := Decode(s)
			if err != nil {
				t.Fatalf("Decode(%q) unexpected err: %v", s, err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("Decode(%q) = %x, want %x", s, got, want)
			}
			appended, err := AppendDecode([]byte("hdr:"), s)
			if err != nil {
				t.Fatalf("AppendDecode(%q) unexpected err: %v", s, err)
			}
			if !bytes.Equal(appended, append([]byte("hdr:"), want...)) {
				t.Fatalf("AppendDecode(%q) = %x, want hdr:%x", s, appended, want)
			}
			reenc := Encode(want)
			if reenc != s {
				t.Fatalf("Encode(Decode(%q)) = %q", s, reenc)
			}
		}
	}
}

func TestVarLenLengths0To600(t *testing.T) {
	rng := rand.New(rand.NewSource(303))
	for n := 0; n <= 600; n++ {
		// Random with varying leading zeros.
		zeroCounts := []int{0, 1, n}
		if n >= 8 {
			zeroCounts = append(zeroCounts, 7, 8, 9, n/2)
		}
		for _, z := range zeroCounts {
			if z > n {
				continue
			}
			src := make([]byte, n)
			rng.Read(src)
			for i := 0; i < z; i++ {
				src[i] = 0
			}
			if z < n && src[z] == 0 {
				src[z] = byte(rng.Intn(255) + 1)
			}
			checkEncodeDecodeOracle(t, src)
		}
		// All 0xff for key word/chunk boundaries and periodic lengths.
		if n <= 80 || n%17 == 0 || n%8 == 0 || n%8 == 1 || n%8 == 7 {
			allFF := bytes.Repeat([]byte{0xff}, n)
			checkEncodeDecodeOracle(t, allFF)
		}
	}
}

func TestVarLenLargePayloads(t *testing.T) {
	rng := rand.New(rand.NewSource(404))
	for _, n := range []int{1024, 1232, 4096, 16384} {
		// 1. Random payload
		rnd := make([]byte, n)
		rng.Read(rnd)
		if rnd[0] == 0 {
			rnd[0] = 0x42
		}
		checkEncodeDecodeOracle(t, rnd)

		// 2. Leading zeros + random tail
		zRnd := make([]byte, n)
		rng.Read(zRnd[19:])
		if zRnd[19] == 0 {
			zRnd[19] = 1
		}
		checkEncodeDecodeOracle(t, zRnd)

		// 3. All 0xff (maximum limb carries)
		allFF := bytes.Repeat([]byte{0xff}, n)
		checkEncodeDecodeOracle(t, allFF)

		// 4. All zeros
		allZero := make([]byte, n)
		checkEncodeDecodeOracle(t, allZero)

		// 5. Sparse single byte at end
		sparse := make([]byte, n)
		sparse[n-1] = 0x3a // 58
		checkEncodeDecodeOracle(t, sparse)
	}
}

func TestVarLenInvalidCharsEveryPosition(t *testing.T) {
	badBytes := []byte{'0', 'O', 'I', 'l', 0x00, ' ', '+', '/', 0x7f, 0x80, 0xff}
	lengths := []int{1, 2, 5, 9, 10, 11, 19, 20, 21, 30, 75}

	for _, n := range lengths {
		base := make([]byte, n)
		for i := range base {
			base[i] = Alphabet[(i*13+5)%58]
		}
		for pos := 0; pos < n; pos++ {
			for _, bad := range badBytes {
				buf := append([]byte(nil), base...)
				buf[pos] = bad
				// Also place another invalid byte later to ensure FIRST index wins.
				if pos+1 < n {
					buf[n-1] = '0'
				}
				s := string(buf)

				_, err := Decode(s)
				var ice InvalidCharacterError
				if !errors.As(err, &ice) {
					t.Fatalf("Decode(len=%d, pos=%d, bad=%#x) err=%v, want InvalidCharacterError", n, pos, bad, err)
				}
				if ice.Char != bad || ice.Index != pos {
					t.Fatalf("Decode(len=%d, pos=%d, bad=%#x) got %+v, want Char=%#x Index=%d", n, pos, bad, ice, bad, pos)
				}

				prefix := []byte("keep:")
				gotDst, err := AppendDecode(prefix, s)
				if !errors.As(err, &ice) || ice.Char != bad || ice.Index != pos {
					t.Fatalf("AppendDecode(len=%d, pos=%d, bad=%#x) err=%v", n, pos, bad, err)
				}
				if !bytes.Equal(gotDst, prefix) {
					t.Fatalf("AppendDecode modified dst on error: got %q, want %q", gotDst, prefix)
				}
			}
		}
	}
}

func checkEncodeDecodeOracle(t *testing.T, src []byte) {
	t.Helper()
	wantEnc := referenceEncode(src)

	if got := Encode(src); got != wantEnc {
		t.Fatalf("Encode(len=%d): got len=%d %q, want len=%d %q", len(src), len(got), got, len(wantEnc), wantEnc)
	}
	if got := encodeGeneral(src); got != wantEnc {
		t.Fatalf("encodeGeneral(len=%d): got len=%d %q, want len=%d %q", len(src), len(got), got, len(wantEnc), wantEnc)
	}
	if got := AppendEncode([]byte("p:"), src); string(got) != "p:"+wantEnc {
		t.Fatalf("AppendEncode(len=%d) mismatch", len(src))
	}
	if got := appendEncodeGeneral([]byte("p:"), src); string(got) != "p:"+wantEnc {
		t.Fatalf("appendEncodeGeneral(len=%d) mismatch", len(src))
	}

	gotDec, err := Decode(wantEnc)
	if err != nil {
		t.Fatalf("Decode(len=%d) unexpected error: %v", len(src), err)
	}
	if !bytes.Equal(gotDec, src) {
		t.Fatalf("Decode(len=%d): got %x, want %x", len(src), gotDec, src)
	}

	gotAppDec, err := AppendDecode([]byte("d:"), wantEnc)
	if err != nil {
		t.Fatalf("AppendDecode(len=%d) unexpected error: %v", len(src), err)
	}
	if !bytes.Equal(gotAppDec, append([]byte("d:"), src...)) {
		t.Fatalf("AppendDecode(len=%d) mismatch", len(src))
	}
}
