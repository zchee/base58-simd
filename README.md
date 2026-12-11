# base58-simd

Fast Bitcoin-alphabet base58 for Go, with SIMD-accelerated fixed-width fast
paths for 32- and 64-byte values (hashes, public keys, signatures).

## API

    Encode / AppendEncode            arbitrary length (radix-58^10 uint64 arithmetic)
    Decode / AppendDecode            arbitrary length
    Encode32 / AppendEncode32        fixed 32-byte fast path
    Decode32                         fixed 32-byte fast path (canonical 32-byte values only)
    Encode64 / AppendEncode64        fixed 64-byte fast path
    Decode64                         fixed 64-byte fast path
    Backend                          active fixed-width backend ("neon", "avx512", "avx2", "scalar")

The `Append*` variants append to a caller-provided buffer and do not allocate
for payloads up to 256 bytes. Fixed-width decode rejects non-canonical
encodings (wrong length, value overflow, surplus leading `1`s) with
`ErrInvalidLength` / `ErrOverflow`, and reports the first bad byte with
`InvalidCharacterError{Char, Index}`.

## Backends

| GOOS/GOARCH | backend | requirement |
|---|---|---|
| darwin/arm64, linux/arm64 | NEON (hand-written Go assembly) | Go toolchain with `GOEXPERIMENT=simd` |
| linux/amd64, darwin/amd64 | AVX-512 (VBMI) or AVX2 (Go assembly), gated at runtime by CPUID | `GOEXPERIMENT=simd` |
| others | scalar | — |

Every SIMD file is gated with `//go:build <arch> && goexperiment.simd`, so the
package builds and passes its full test suite on stock toolchains and runs the
scalar implementations. The radix-conversion and magic-division tables are
generated from first principles by `go generate ./...` (see `internal/gen`).

## Performance

Medians of 3 runs, `ns/op`, 0 allocations unless noted.

Apple M3 Max, darwin/arm64:

| op | scalar | NEON | speedup |
|---|---|---|---|
| Encode32 | 94.8 | 30.3 (1 alloc) | 3.1x |
| AppendEncode32 | 84.9 | 16.5 | 5.1x |
| Decode32 | 66.2 | 9.2 | 7.2x |
| Encode64 | 257.3 | 55.3 (1 alloc) | 4.7x |
| AppendEncode64 | 229.7 | 38.8 | 5.9x |
| Decode64 | 185.6 | 20.4 | 9.1x |

Xeon Platinum 8481C, linux/amd64 (runtime-dispatched AVX-512 backend):

| op | scalar | AVX-512 | speedup |
|---|---|---|---|
| Encode32 | 174.9 | 67.2 (1 alloc) | 2.6x |
| AppendEncode32 | 133.6 | 39.7 | 3.4x |
| Decode32 | 118.4 | 50.9 | 2.3x |
| Encode64 | 368.2 | 141.9 (1 alloc) | 2.6x |
| AppendEncode64 | 331.4 | 92.1 | 3.6x |
| Decode64 | 278.8 | 76.1 | 3.7x |

Variable-length codec on the same M3 Max: `AppendDecode` of a 32-byte value in
~37 ns (~1.15 GB/s), 1 KiB in ~4.4 us, 4 KiB in ~53 us; `AppendEncode` 32 B
~82 ns, 128 B ~388 ns. See [docs/benchmarks-2026-12.md](docs/benchmarks-2026-12.md)
for the full report, including competitor comparisons against
`fluxrpc/base58`, `mr-tron/base58` and `btcutil/base58`.

## Implementation notes

The fixed-width paths implement the Firedancer radix-conversion algorithm: the
input is read as big-endian 32-bit words, multiplied by precomputed constants
into base-58^5 limbs (u64), normalized by carry propagation, and each limb is
expanded into five base58 digits; decoding applies the exact matrix inverse
with a vectorized carry chain and canonicality checks. The matrices and the
reciprocal-division (magic) constants are derived with `math/big` by
`internal/gen` and spot-checked against independently published constants.
See [docs/base58-survey-2026-12.md](docs/base58-survey-2026-12.md) for the
implementation survey this design is based on.

## License

BSD-3-Clause.
