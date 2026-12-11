// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import "testing"

func TestGeneratedTables(t *testing.T) {
	if encTable32[0][0] != 513735 || encTable32[0][7] != 379377856 ||
		encTable32[6][6] != 6 || encTable32[4][4] != 280 || encTable32[7][7] != 1 {
		t.Fatal("encTable32 does not match published Firedancer/ClickHouse spot values")
	}
	if encTable64[0][0] != 2631 || encTable64[0][16] != 454901440 || encTable64[15][16] != 1 {
		t.Fatal("encTable64 does not match published Firedancer/ClickHouse spot values")
	}
	if decTable32[0][0] != 1277 || decTable32[8][7] != 1 {
		t.Fatalf("decTable32 spot-check failed: got [0][0]=%d [8][7]=%d", decTable32[0][0], decTable32[8][7])
	}
	if decTable64[0][0] != 249448 || decTable64[17][15] != 1 {
		t.Fatalf("decTable64 spot-check failed: got [0][0]=%d [17][15]=%d", decTable64[0][0], decTable64[17][15])
	}
	if radixB != 656356768 {
		t.Fatal("radixB != 58^5")
	}
	if macAVX232[0][0][0] != 513735 || macAVX232[0][0][1] != 0 ||
		macAVX232[0][1][4] != 141436834 || macAVX232[7][1][6] != 1 || macAVX232[7][1][7] != 0 {
		t.Fatal("macAVX232 packing is wrong")
	}
	if macAVX51232[0][0][0] != 513735 || macAVX51232[0][0][1] != 0 ||
		macAVX51232[0][0][14] != 379377856 || macAVX51232[7][0][14] != 1 {
		t.Fatal("macAVX51232 packing is wrong")
	}
	if decAVX232[0][0][0] != 1277 || decAVX232[8][1][6] != 1 {
		t.Fatal("decAVX232 packing is wrong")
	}
	if decAVX51232[0][0][0] != 1277 || decAVX51232[8][0][14] != 1 {
		t.Fatal("decAVX51232 packing is wrong")
	}
}
