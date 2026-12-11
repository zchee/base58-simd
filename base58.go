// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

// Package base58 provides Bitcoin-alphabet base58 encoding and decoding,
// with SIMD-accelerated fixed-width fast paths for 32- and 64-byte values
// on arm64 (NEON) and amd64 (AVX2 / AVX-512).
package base58

import (
	"errors"
	"fmt"
)

// Alphabet is the Bitcoin base58 alphabet.
const Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// Maximum and minimum encoded lengths of 32- and 64-byte values.
const (
	MinEncodedLen32 = 32
	MaxEncodedLen32 = 44
	MinEncodedLen64 = 64
	MaxEncodedLen64 = 88
)

// InvalidCharacterError reports a byte that is not in Alphabet.
type InvalidCharacterError struct {
	Char  byte
	Index int
}

func (e InvalidCharacterError) Error() string {
	return fmt.Sprintf("base58: invalid character %#q at index %d", e.Char, e.Index)
}

// ErrInvalidLength reports an input whose length cannot encode/decode the
// requested fixed width.
var ErrInvalidLength = errors.New("base58: invalid length")

// ErrOverflow reports a value that does not fit the requested output size.
var ErrOverflow = errors.New("base58: value overflows output size")

// decodeTable maps Alphabet bytes to digit values (0..57), everything else to -1.
var decodeTable = [256]int8{
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, 0, 1, 2, 3, 4, 5, 6, 7, 8, -1, -1, -1, -1, -1, -1,
	-1, 9, 10, 11, 12, 13, 14, 15, 16, -1, 17, 18, 19, 20, 21, -1,
	22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32, -1, -1, -1, -1, -1,
	-1, 33, 34, 35, 36, 37, 38, 39, 40, 41, 42, 43, -1, 44, 45, 46,
	47, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
	-1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1,
}
