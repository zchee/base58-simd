// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

package base58

import "testing"

func FuzzRoundTrip(f *testing.F) {
	f.Add([]byte(""))
	f.Add([]byte("hello world"))
	f.Add([]byte{0})
	f.Add([]byte{0, 0, 1})
	f.Add(make([]byte, 32))
	f.Add(make([]byte, 64))
	max32 := make([]byte, 32)
	for i := range max32 {
		max32[i] = 0xff
	}
	f.Add(max32)

	f.Fuzz(func(t *testing.T, b []byte) {
		s := Encode(b)
		if want := referenceEncode(b); s != want {
			t.Fatalf("Encode(%x) = %q, want %q", b, s, want)
		}
		got, err := Decode(s)
		if err != nil {
			t.Fatalf("Decode(Encode(%x)) errored: %v", b, err)
		}
		if string(got) != string(b) {
			t.Fatalf("Decode round-trip mismatch for %x: got %x", b, got)
		}
		if len(b) == 32 {
			arr := (*[32]byte)(b)
			if s2 := Encode32(arr); s2 != s {
				t.Fatalf("Encode32(%x) = %q, want %q", b, s2, s)
			}
			back, err := Decode32(s)
			if err != nil || string(back[:]) != string(b) {
				t.Fatalf("Decode32(%q) = (%x, %v), want %x", s, back, err, b)
			}
		}
		if len(b) == 64 {
			arr := (*[64]byte)(b)
			if s2 := Encode64(arr); s2 != s {
				t.Fatalf("Encode64(%x) = %q, want %q", b, s2, s)
			}
			back, err := Decode64(s)
			if err != nil || string(back[:]) != string(b) {
				t.Fatalf("Decode64(%q) = (%x, %v), want %x", s, back, err, b)
			}
		}
	})
}

func FuzzDecodeFixed(f *testing.F) {
	f.Add("11111111111111111111111111111111")
	f.Add("22222222222222222222222222222222")
	f.Add("zzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzzz")
	f.Fuzz(func(t *testing.T, s string) {
		ref, rerr := referenceDecode(s)
		got32, err32 := Decode32(s)
		if rerr == nil && len(ref) == 32 {
			if err32 != nil || string(got32[:]) != string(ref) {
				t.Fatalf("Decode32(%q) = (%x, %v), want (%x, nil)", s, got32, err32, ref)
			}
		} else if err32 == nil {
			t.Fatalf("Decode32(%q) succeeded (%x), oracle len=%d err=%v", s, got32, len(ref), rerr)
		}

		got64, err64 := Decode64(s)
		if rerr == nil && len(ref) == 64 {
			if err64 != nil || string(got64[:]) != string(ref) {
				t.Fatalf("Decode64(%q) = (%x, %v), want (%x, nil)", s, got64, err64, ref)
			}
		} else if err64 == nil {
			t.Fatalf("Decode64(%q) succeeded (%x), oracle len=%d err=%v", s, got64, len(ref), rerr)
		}
	})
}
