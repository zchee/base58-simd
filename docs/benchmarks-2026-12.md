# Benchmark report (December 2026)

All numbers measured 2026-12-11 with `go test -bench ... -benchtime=300-500ms
-count=3`, medians reported. Backends: NEON (darwin/arm64 hand-written Go
assembly), AVX-512 (linux/amd64, runtime CPUID dispatch to VBMI kernels).
Scalar numbers come from the same source tree built with `GOEXPERIMENT=none`
(the scalar fallback), so the comparison is apples-to-apples.

## Fixed-width 32/64-byte operations

### Apple M3 Max (darwin/arm64, NEON)

| op | ns/op | MB/s | allocs |
|---|---:|---:|---:|
| Encode32 (string) | 30.3 | 1056 | 1 (48 B) |
| AppendEncode32 | 16.5 | 1936 | 0 |
| Decode32 | 9.2 | 4660 | 0 |
| Encode64 (string) | 55.3 | 1185 | 1 (96 B) |
| AppendEncode64 | 38.8 | 1650 | 0 |
| Decode64 | 20.4 | 4267 | 0 |

Scalar baseline on the same host: Encode32 94.8, AppendEncode32 84.9,
Decode32 66.2, Encode64 257.3, AppendEncode64 229.7, Decode64 185.6 ns/op.

### Intel Xeon Platinum 8481C (linux/amd64, AVX-512 VBMI)

| op | ns/op | MB/s | allocs |
|---|---:|---:|---:|
| Encode32 (string) | 67.2 | 476 | 1 (48 B) |
| AppendEncode32 | 39.7 | 811 | 0 |
| Decode32 | 50.9 | 849 | 0 |
| Encode64 (string) | 141.9 | 454 | 1 (96 B) |
| AppendEncode64 | 92.1 | 696 | 0 |
| Decode64 | 76.1 | 1144 | 0 |

Scalar baseline on the same host: Encode32 174.9, AppendEncode32 133.6,
Decode32 118.4, Encode64 368.2, AppendEncode64 331.4, Decode64 278.8 ns/op.

`Encode32/64` return a `string`, which accounts for their single allocation;
use the `Append*` variants for zero-allocation hot paths.

## Variable-length operations (darwin/arm64, scalar radix-58^10)

| payload | Encode | AppendEncode | Decode | AppendDecode |
|---|---:|---:|---:|---:|
| 16 B | 35.6 ns | 35.6 ns | 23.6 ns | 23.6 ns |
| 128 B | 388 ns | 395 ns | 156 ns | 160 ns |
| 256 B | 1.24 us | 1.28 us | 408 ns | 414 ns (0 allocs) |
| 1 KiB | 16.6 us | 17.0 us | 4.24 us | 4.40 us |
| 4 KiB | 257 us | 257 us | 52.0 us | 52.4 us |

The `Append*` variants are allocation-free up to 256-byte payloads; above that
they allocate only the destination buffer growth (caller-provided `dst` with
sufficient capacity avoids even that).

## Competitor comparison (Apple M3 Max, medians, ns/op)

From the companion harness (fluxrpc/base58 v1.2.1, mr-tron/base58 v1.3.1,
btcutil v1.2.0). `base58-simd` fixed-width rows use the NEON backend.

| case | base58-simd | fluxrpc | mr-tron | btcutil |
|---|---:|---:|---:|---:|
| AppendEncode 32 B | 16.5 | 31.8 | 119.5 | 188.7 |
| Decode32 32 B | 9.2 | 27.8 | 60.1 | 163.9 |
| AppendEncode 64 B | 38.8 | 126.0 | 318.8 | 430.6 |
| Decode64 64 B | 20.4 | 97.2 | 103.6 | 295.9 |
| AppendDecode 1 KiB | 4.40 us | 4.99 us | 7.65 us | 9.42 us |
| AppendDecode 4 KiB | 52.4 us | 69.2 us | 120.7 us | 88.0 us |

On linux/amd64 (Xeon 8481C) the AVX-512 backend leads the same competitors by
28-154% on 1 KiB and 4 KiB decode.

## Notes and known gaps

- The AVX-512 fixed-width kernels are latency-bound on the serial carry chain;
  the sub-20 ns target was not reached (AppendEncode32 39.7 ns, Decode32
  50.9 ns). Remaining optimizations identified: fuse MAC+FIN and VALID+PACK
  into single asm TEXTs, replace the 4-level dependent digit-pack chain, and
  replace the iterative vector carry loop with a scalar carry chain.
- On AVX2-only machines the encode MAC is vectorized, but `Decode32/Decode64`
  currently fall back to the scalar decoder; AVX2 decode kernels are future
  work.
- Host noise on the shared Xeon VM is ±20% between runs; treat absolute
  cross-host comparisons accordingly.
- Reproduce: `go test -run='^$' -bench=. -benchtime=500ms -count=3 .` on each
  host (cross-compile with `GOOS=linux GOARCH=amd64 go test -c` for the Xeon).
