# Fastest Base58 Implementations: A Survey (December 2026)

Survey date: 2026-12-11.

Scope: publicly available base58 codecs with SIMD-accelerated (or otherwise state-of-the-art) encoding and decoding, covering x86_64 and aarch64 (arm64).
Language-agnostic.
All performance figures below are quoted from their original source together with the machine that produced them; figures measured on different machines are not directly comparable.

## Summary

- Nearly every fast base58 implementation in 2026 descends from Jump Crypto's Firedancer `fd_base58`: the input is split into 32-bit words, each word is multiplied by precomputed conversion constants into base-58^5 limbs (u64), the limbs are normalized by carry propagation, and each limb expands into five base58 digits.[21][22]
- The strongest implementations covering both x86_64 and aarch64 in one codebase are `tape-base58` (Rust; NEON + AVX2 + AVX-512/VBMI with runtime dispatch)[1][23] and `faster-base58` (Rust; NEON + AVX2 + AVX-512F/IFMA + Wasm SIMD128, plus an NTT-based path for large inputs)[12].
- The fastest measured implementation on x86_64 for fixed 32/64-byte values is `braid58` (C; AVX-512 with IFMA and VBMI): 7.46 GiB/s decode64 and 5.08 GiB/s decode32 on a Threadripper PRO 9995WX.[20]
- On aarch64, the best measured numbers are `tape-base58`'s NEON kernels (decode_32 12.8 ns, encode_32 13.7 ns on an Apple M4)[23]; `faster-base58` reports the same class on an M5 Pro (32 B encode 11.8 ns, decode 13.4 ns)[12].
- For variable-length and large payloads, `faster-base58` stands alone with NTT/polynomial-CRT conversion: a 4 MiB encode takes 169 ms on an M5 Pro, where quadratic codecs need seconds to minutes at KiB scales.[12]
- In Go, the state of the art is AVX2 fixed-width kernels only (solana-go, fluxrpc/base58); none of the surveyed Go implementations ships NEON or AVX-512 kernels.[6][9]

## 1. The dominant algorithm: the Firedancer lineage

Firedancer's `fd_base58` (C, under `src/ballet/base58/`) avoids big-number division by 58 entirely.[21][22]
The input is treated as a vector of big-endian 32-bit words; each word is multiplied by a precomputed table of its value in base 58^5, accumulated into u64 limbs, normalized in radix 58^5 (656,356,768), and each limb is expanded into five base58 digits.[21]
ClickHouse's adaptation (`src/Common/Base58.cpp`, adapted 2026 from Firedancer with its Apache-2.0 attribution retained in the header) shows the scalar reference — `enc_table_32` and `enc_table_64` constant matrices (8x8 and 16x17 u32 entries), u32-by-u64 multiply-accumulate, `R1div = 656356768` (58^5) normalization — plus AVX2 kernels for the fixed 32/64-byte paths, and a general decoder built from u64 passes with 128-bit multiplies and cancellation-safe work accounting.[21]

The Firedancer tree ships `fd_base58.c`, `fd_base58.h`, `fd_base58_avx.h` (the AVX2 header, present since March 2023), `fd_base58_tmpl.c`, fuzzers and tests; the module has an AVX2 header but no NEON counterpart.[22]

Derivatives of the algorithm, by language:

- Rust ports: `five8` (a Rust port of fd_base58)[13] and `fd_bs58` ("based off the original C implementation from Jump Crypto's Firedancer repo")[16].
- Rust re-implementations: `tape-base58` (algorithm reused, no code included; the Firedancer part is Apache-2.0)[1] and `basekit`[7].
- Go: the solana-go base58 package, a port of the Firedancer matrix-multiply later given AVX2 assembly kernels[9], and `fluxrpc/base58`, an extended port of the Firedancer/solana-go work[6].
- C++: ClickHouse's `Base58.cpp`[21].
- C#/.NET: `unsafePtr/Base58Encoding`, a Firedancer-like mixed-radix conversion with a 58^5 intermediate[8].

Independent approaches:

- `seelabs/base58` (C++, XRP Ledger, 2022): the classic scalar technique — convert through a 58^10 intermediate (the largest power of 58 that fits a u64) using __int128 multiplies; roughly 10x faster encoding and 15x faster decoding than its reference, and not SIMD.[19]
- `faster-base58` (Rust, 2026): NTT plus polynomial CRT (three primes, base-58^5 radix encoder) for the multiply-heavy large-input path, with SIMD leaves across portable, NEON, AVX2, AVX-512F and Wasm SIMD128.[12]
- `base58-turbo` (Rust, 2026): radix-58^2 limbs with repeated normalization, scalar-first and 100% safe Rust, as characterized by braid58's comparison table and by its own README.[18][20]

## 2. Implementation directory

| Implementation | Language | License | x86_64 | aarch64 | Input scope | Latest activity |
|---|---|---|---|---|---|---|
| tape-base58 (spool-labs) | Rust | Apache-2.0[1] | AVX2, AVX-512/VBMI (runtime cpuid)[1] | NEON (vqtbl4-based)[1] | fixed 32/64 B + any-length (capped at 4096 B / one 1232 B packet)[1] | v0.2.0, Sep-Oct 2026[1] |
| faster-base58 (elichai) | Rust | MIT OR Apache-2.0[12] | AVX2, AVX-512F/IFMA kernels (runtime CPU selection)[12] | NEON[12] | any length + fixed 32/64 B frames[12] | v0.2.1, 2026-12-02[12] |
| braid58 (Rubenduburck) | C (+ Rust API) | MIT[2] | AVX2, AVX-512 (F/DQ/BW/VL/IFMA/VBMI, compile-time)[2] | none — x86-64 only[2] | fixed 32/64 B only[2] | v0.1.0, 2026-08-16[2][3] |
| base58-turbo (hacer-bark) | Rust | 0BSD OR Apache-2.0[11][18] | scalar; an AVX2 path existed in 0.3.0 via the `unsafe-simd` feature[20] | portable scalar | any length, all common alphabets[18] | v0.4.3, 2026-12-07[11][18] |
| five8 | Rust | — | AVX2 (compile-time dispatch)[13][23] | no vector path[23] | fixed 32/64 B only[13] | v1.0.0[13] |
| fd_base58 (Firedancer) | C | Apache-2.0[1] | AVX2 (`fd_base58_avx.h`)[22] | portable C only[22] | fixed 32/64 B | in-tree since 2023[22] |
| fd_bs58 | Rust | — | port of the C implementation[16] | portable | fixed 32/64 B[16] | [16] |
| solana-go/base58 | Go (+ assembly) | — | AVX2 (runtime x/sys/cpu or GOAMD64=v3)[9] | scalar; NEON explicitly deferred[9] | fixed 32/64 B[9] | PR #479 merged 2026-08[9] |
| fluxrpc/base58 | Go (+ assembly) | Apache-2.0 (+ scoped MIT for modifications)[6] | AVX2 (runtime CPUID)[6] | scalar assembly only[6] | fixed 32/64 B + variable length[6][15] | v1.2.1, 2026-10-07[6] |
| ClickHouse Base58 | C++ | Apache-2.0 (Firedancer attribution)[21] | AVX2 (compile-gated `__AVX2__`)[21] | portable scalar[21] | fixed 32/64 B fast paths + general decode[21] | production (26.8 LTS)[25] |
| Base58Encoding | C#/.NET | — | Vector256 (widest available)[8] | Vector128 (widest available)[8] | fixed 32/64 B fast paths + general[8] | [8] |
| basekit (rust-basekit) | Rust | MIT OR Apache-2.0[7] | SSSE3 -> AVX2 -> AVX-512 -> VBMI (opt-in features, runtime dispatch)[7] | NEON (documented for base16/32/64; base58 NEON not documented)[7] | all bases incl. base58[7] | v0.7.0, 2026-09[7] |
| bsv58 | Rust (`rust` branch) | MIT[4] | AVX2 claimed (std::simd)[5] | NEON claimed[5] | Bitcoin SV only[5] | v0.1.1, 2025-11; main branch moved to the Zeta language (scalar)[4] |
| seelabs/base58 | C++ | — | scalar (58^10 + __int128)[19] | portable scalar[19] | XRP Ledger | 2022, single commit[19] |
| mr-tron/base58 | Go | — | scalar (trezor-crypto derived)[24] | portable scalar[24] | any length | classic baseline[24] |

## 3. Benchmarks, as reported

### 3.1 tape-base58 (Rust), measured 2026-08-13

All tape-base58 numbers in this section come from its `BENCHMARKS.md`.[23]

Fixed width, AMD Ryzen 5 9600X (Zen 5) under `-Ctarget-cpu=x86-64-v2`, the flags Agave builds with:[23]

| operation | tape | five8 | bs58 | vs five8 | vs bs58 |
|---|---|---|---|---|---|
| encode_32 | 19.1 ns | 39.2 ns | 676 ns | 2.1x | 35x |
| encode_64 | 22.9 ns | 106.3 ns | 2,914 ns | 4.6x | 127x |
| decode_32 | 15.4 ns | 36.1 ns | 248 ns | 2.3x | 16x |
| decode_64 | 21.5 ns | 94.1 ns | 944 ns | 4.4x | 44x |

Fixed width, Apple M4 (stock flags); five8 has no aarch64 vector path, so this is NEON against five8's scalar:[23]

| operation | tape | five8 | bs58 | vs five8 | vs bs58 |
|---|---|---|---|---|---|
| encode_32 | 13.7 ns | 32.0 ns | 1,024 ns | 2.3x | 74x |
| encode_64 | 45.8 ns | 110.9 ns | 3,339 ns | 2.4x | 73x |
| decode_32 | 12.8 ns | 32.8 ns | 409 ns | 2.6x | 32x |
| decode_64 | 27.0 ns | 99.4 ns | 1,339 ns | 3.7x | 50x |

Zen 3 (AVX2-only) and Emerald Rapids rows in the source confirm the same margins on other microarchitectures — decode_64 is 4.4x against five8 on both AMD parts.[23]

By path (Zen 5, stock flags, one binary with each path pinned at runtime):[23]

| operation | portable | AVX2 | AVX-512 |
|---|---|---|---|
| encode_64 | 45.5 ns | 36.1 ns | 25.1 ns |
| decode_32 | 27.0 ns | 14.5 ns | 14.5 ns |
| decode_64 | 86.6 ns | 20.6 ns | 21.0 ns |
| encode_64_batch (64 inputs) | 3.40 us | 3.12 us | 2.65 us |
| decode_32_batch (64 inputs) | 1.47 us | 549 ns | 549 ns |
| decode_64_batch (64 inputs) | 5.12 us | 1.27 us | 1.29 us |

Any-length codec: a 1232-byte transaction encodes in 7.3 us on an M4, against 1.41 ms for `bs58`; input is capped — 4096 B with the `alloc` feature, one 1232 B packet without — because the conversion is still quadratic.[1]

The methodology is the most careful in the field: nine machines stamped with date, toolchain and flags, reproduction commands, and four documented traps — runtime vs compile-time dispatch, Agave's `x86-64-v2` build flags, 7-13% build-to-build variance, and `-C target-cpu=native` auto-vectorizing the portable path.[23]
Runtime dispatch is a design feature: under Agave's validator build flags five8 compiles to scalar while tape-base58 still reaches AVX-512 through cpuid, which is where its 2-5x margin over five8 comes from.[1][23]
Routing is measurement-driven — for example Zen 4 double-pumps AVX-512, so the AVX2 key encoder (15% faster there) is selected instead.[1]

### 3.2 faster-base58 (Rust), measured 2026-12-02

All faster-base58 numbers in this section come from its README, which stamps the measurement date and source commit.[12]

Apple M5 Pro (Rust 1.99.1, AArch64), `Auto` feature set, warm timings with reused caller output:[12]

| payload | encode | decode | bs58 enc/dec | five8 enc/dec |
|---|---|---|---|---|
| 32 B | 11.9 ns | 13.5 ns | 797 ns / 328 ns | 31.4 ns / 32.2 ns |
| 64 B | 23.6 ns | 25.6 ns | 2.93 us / 1.16 us | 75.3 ns / 95.1 ns |
| 512 B | 1.55 us | 514 ns | 233 us / 77.2 us | — |
| 4 KiB | 39.6 us | 25.4 us | 15.2 ms / 5.05 ms | — |
| 64 KiB | 1.49 ms | 931 us | 3.91 s / 1.3 s | — |
| 1 MiB | 35.4 ms | 24.9 ms | — | — |
| 4 MiB | 169 ms | 123 ms | — | — |

AMD EPYC 9B45 (Zen 5), generic x86-64 flags with runtime CPU selection:[12]

| payload | encode | decode | bs58 enc/dec | five8 enc/dec |
|---|---|---|---|---|
| 32 B | 30 ns | 23.9 ns | 900 ns / 321 ns | 54.7 ns / 48.6 ns |
| 64 B | 31.6 ns | 44.8 ns | 3.87 us / 1.24 us | 115 ns / 128 ns |
| 512 B | 1.58 us | 836 ns | 281 us / 93.4 us | — |
| 4 KiB | 53.3 us | 15.7 us | 18 ms / 5.87 ms | — |
| 64 KiB | 1.93 ms | 897 us | 4.61 s / 1.49 s | — |
| 1 MiB | 41.1 ms | 23.4 ms | — | — |
| 4 MiB | 192 ms | 115 ms | — | — |

The optional `cache` feature improves 512 B encode to 586 ns and 4 KiB encode to 28.8 us on the M5 Pro, retaining up to ~18.7 MiB of reusable tables.[12]
IFMA kernels exist only on x86-64, and the `compact` feature trades kernel widths for code size.[12]
The crate is `no_std` by default, has a zero-internal-allocation mode, an optional Base58Check feature, and MSRV Rust 1.95; correctness infrastructure includes differential tests, sanitizer and Miri fuzzing, Kani proofs and OSS-Fuzz integration.[12]

### 3.3 braid58 (C)

braid58's benchmark data lives in its `BENCHMARKS.md` and cross-validates outputs against comparators before timing.[17][20]

Native throughput on AMD Ryzen Threadripper PRO 9995WX — pinned CPU 31, GCC 16.2.1, TSC calibrated at 2.5 GHz, fifteen trials of one million calls:[20]

| target | operation | median ticks | Mcalls/s | GiB/s |
|---|---|---|---|---|
| AVX-512 | Encode32 | 26.49 | 94.38 | 2.813 |
| AVX-512 | Decode32 | 20.17 | 123.94 | 5.079 |
| AVX-512 | Encode64 | 83.54 | 29.93 | 1.784 |
| AVX-512 | Decode64 | 27.48 | 90.99 | 7.457 |
| AVX2 | Encode32 | 54.91 | 45.52 | 1.357 |
| AVX2 | Decode32 | 29.05 | 86.04 | 3.526 |
| AVX2 | Encode64 | 103.07 | 24.26 | 1.446 |
| AVX2 | Decode64 | 67.89 | 36.82 | 3.018 |

GiB/s counts binary input bytes for encode and encoded bytes for decode.[20]

In the same run against Base58 Turbo 0.3.0 built with its `unsafe-simd` AVX2 path (`-C target-cpu=znver5`), braid58 wins decode_32 by 38.9% and decode_64 by 16.6%, with encodes within run-to-run noise.[20]
In a paired Criterion run, braid58 AVX2 Decode32 is 11.09 ns (3.70 GiB/s) vs Turbo 17.20 ns, and braid58 AVX-512 Decode32 reaches 8.20 ns (5.00 GiB/s) with Decode64 at 11.24 ns (7.29 GiB/s).[20]
The gate against Turbo — Encode32 41.3% fewer ticks, Decode32 48.0%, Encode64 13.2%, Decode64 67.1% — verifies outputs before timing and alternates call order.[20]
Batch encoders: `braid58_encode_32x3` runs 39.23 ticks/value on AVX2 (a 31.1% reduction vs single-value) and 22.33 ticks/value on AVX-512 (20.3%).[20]
`make bench` also cross-validates against five8 1.0.0 and Firedancer (commit `e14b9929`) before timing.[20]

Restrictions, as stated by the project: fixed 32/64-byte values only; compile-time target selection — "SIMD builds do not check CPU features"; x86-64 with GCC or Clang only; execution is data-dependent (not constant-time); no independent security audit.[2]
The algorithm uses radix-2^26 input limbs with output accumulators `y_j = sum_i(x_i * M_ij)`, joined by carry propagation in radix 58^6 (AVX-512 Encode32) and 58^5 (AVX2, Encode64).[2]

### 3.4 base58-turbo (Rust)

v0.4.3 (2026-12-07), published on crates.io, is 100% safe Rust — `#![forbid(unsafe_code)]` unconditional on every feature/target combination per the current README — `no_std` capable, with every common alphabet (Bitcoin, Monero, Ripple, Flickr, custom) and a dedicated Monero block-chunked `xmr` module.[11][18]
The former GitHub location (github.com/hacer-bark/base58-turbo) now returns 404; the project hosts itself on a Forgejo instance (tee-git.com) instead.[10][18]

Throughput on AWS c8a.large (AMD EPYC 9R45, Zen 5), `cargo bench` medians:[18]

| payload | encode | decode |
|---|---|---|
| 16 B | 528 MiB/s | 890 MiB/s |
| 32 B | 663 MiB/s | 868 MiB/s |
| 64 B | 757 MiB/s | 1,011 MiB/s |
| 128 B | 365 MiB/s | 958 MiB/s |

Turbo reports 80-95% faster than `bs58` and `base58` at every payload size, and faster than five8 on decode (~25% at 32 B, ~55% at 64 B), with mixed encode results; the Monero `xmr` module encodes at 0.9-1.5 GiB/s and decodes at 1.4-2.4 GiB/s.[18]
MSRV is Rust 1.87, and licensing is 0BSD OR Apache-2.0.[18]

Historical note: version 0.3.0 shipped an `unsafe-simd` AVX2 path, measured by braid58's gate at up to 2.38-2.42 GiB/s decode32 on Zen 5; the 0.4.x line removed unsafe code entirely.[18][20]

### 3.5 five8 (Rust)

v1.0.0 is a Rust port of fd_base58 for fixed 32/64-byte arrays, widely used in the Solana ecosystem (the SDK uses it to display pubkeys).[13][23]
On a laptop with AVX2 (`-C target-cpu=native`):[13]

| benchmark | five8 | fd_bs58 | bs58-rs |
|---|---|---|---|
| decode_32 | 36 ns | 88 ns | 291 ns |
| decode_64 | 124 ns | 203 ns | 1,092 ns |
| encode_32 | 55 ns | 96 ns | 682 ns |
| encode_64 | 102 ns | 209 ns | 2,781 ns |

Dispatch is compile-time, so under Agave's `x86-64-v2` flags it runs scalar, and there is no aarch64 vector path.[23]
tape-base58 measures 2-5x over five8 under those deployment flags on x86, and 2.3-3.7x on an M4 where five8 is scalar.[1][23]

### 3.6 Go: solana-go and fluxrpc/base58

solana-go PR #479 (merged 2026-08) states that, prior to the PR, the package ran the Firedancer matrix-multiply algorithm with a scalar assembly matmul — pubkey encode ~105 ns and signature encode ~370 ns on a modern server core.[9]
The added AVX2 kernels cut the four fixed-width paths to ~60 ns and ~90 ns encode, and decode from 67 ns to 19 ns (32 B) and 291 ns to 35 ns (64 B), dispatched at runtime via x/sys CPU detection or GOAMD64=v3.[9]
The PR is AVX2 only — NEON kernels were explicitly deferred to a later PR.[9]

fluxrpc/base58 v1.2.1 (2026-10-07) extends that work with fused/append APIs and a heavily optimized variable-length codec, dispatching common 32/64-byte inputs to Firedancer-style matrix-multiply fast paths (AVX2 assembly on amd64 gated by runtime CPU detection, with scalar-assembly and pure-Go fallbacks).[6][15]
Fixed width, median of 13 alternating-order runs:[6]

| operation | solana-go/base58 | fluxrpc/base58 | delta |
|---|---|---|---|
| Encode32 | 62.41 ns | 56.90 ns | 8.8% faster |
| AppendEncode32 | 43.24 ns | 30.81 ns | 28.8% faster |
| Decode32 | 23.33 ns | 19.55 ns | 16.2% faster |
| Encode64 | 95.97 ns | 93.35 ns | 2.7% faster |
| AppendEncode64 | 71.96 ns | 66.28 ns | 7.9% faster |
| Decode64 | 38.15 ns | 30.48 ns | 20.1% faster |

Variable length, public allocating APIs on identical deterministic input:[6]

| input | solana-go enc/dec | fluxrpc enc/dec | speedup enc/dec |
|---|---|---|---|
| 128 B | 14.3 us / 13.2 us | 459 ns / 339 ns | 31x / 39x |
| 256 B | 54.0 us / 48.7 us | 1.21 us / 924 ns | 45x / 53x |
| 512 B | 233 us / 201 us | 3.46 us / 3.17 us | 67x / 63x |
| 1 KiB | 825 us / 746 us | 11.6 us / 10.5 us | 71x / 71x |
| 4 KiB | 14.4 ms / 11.7 ms | 151 us / 147 us | 96x / 80x |
| 16 KiB | 220 ms / 188 ms | 2.00 ms / 1.15 ms | 110x / 164x |
| 64 KiB | 3.40 s / 3.02 s | 16.1 ms / 7.36 ms | 211x / 410x |

The AVX2 kernels are gated by runtime CPUID, arm64 gets scalar assembly only (no NEON kernels), and correctness is cross-validated against Bitcoin Core / bs58 / fd_base58 / five8 test vectors with fuzzing.[6]
The companion blog post documents the same work at the C level: Firedancer main's encode_32 54.351 ns was brought to 36.067 ns, and decode_32 83.894 ns to 38.171 ns, by adding AVX2 kernels to the matrix conversion.[14]

mr-tron/base58 remains the classic pure-Go scalar baseline, with its algorithm adapted from trezor-crypto's base58.c.[24]

### 3.7 Other ecosystems

- ClickHouse (C++): the Firedancer-based `Base58.cpp` with AVX2 fixed-width kernels and a general decoder with u64+__int128 passes, shipped in current releases (26.8 LTS) — a production endorsement of the algorithm.[21][25]
- C#/.NET (`unsafePtr/Base58Encoding`): Firedancer-style mixed-radix conversion (58^5 intermediate) with matrix kernels accelerated through `Vector256`/`Vector128` at the widest available width with scalar fallback, plus a SIMD leading-zero count; 8.5x faster encoding for 32-byte inputs, and roughly 2x against SimpleBase in its own benchmarks.[8]
- basekit (Rust): a multi-base library (base16/32/58/64/85) with x86 SIMD levels SSSE3 through AVX-512/VBMI as opt-in features with runtime dispatch, and NEON kernels documented for base16/32/64; base58 NEON is not documented and the project reports having no aarch64 benchmarking hardware.[7]
- basekit's v0.7.0 claims up to 17x faster base58 encoding and 43x faster decoding over its previous version.[7]
- bsv58 (Rust, Bitcoin SV): claims AVX2/NEON via std::simd with 6.2 GB/s encode and 4.1 GB/s decode on an i9-13900K.[5]
- Those figures are not independently verified and exceed the best cross-checked results on stronger hardware — braid58's 5.08 GiB/s decode32 on a Threadripper PRO 9995WX — so treat them with caution.[20]
- The bsv58 project is MIT-licensed, and its main branch has since moved to an experimental language (Zeta) with scalar-only code.[4]
- seelabs/base58 (C++, XRP Ledger, 2022): 58^10 intermediate with __int128, ~10x encode / ~15x decode over its reference — the classic pre-SIMD scalar speedup.[19]

## 4. Per-architecture verdict

### x86_64

- The raw measured maximum for fixed 32/64-byte values belongs to braid58 AVX-512 (IFMA + VBMI): decode64 7.46 GiB/s, decode32 5.08 GiB/s and encode32 2.81 GiB/s in its native table, and 7.29 GiB/s decode64 in its Criterion run.[20]
- The best deployable choices are runtime-dispatched with portable fallbacks: tape-base58 (AVX-512/VBMI where available, AVX2 below that — e.g. decode_64 20.6 ns on Zen 5)[23], or faster-base58 (AVX-512F/IFMA kernels; 32 B decode 23.9 ns on EPYC 9B45 under generic x86-64 flags).[12]
- On AVX2-only parts — Zen 3 and older, or Skylake-SP without VBMI, which tape-base58's cpuid guard correctly routes to AVX2 — the reference points are braid58 AVX2 decode32 3.53 GiB/s, tape AVX2 decode_32 14.5 ns, and Turbo 0.3.0 AVX2 2.38 GiB/s decode32.[20][23]

### aarch64 (arm64)

- The best measured numbers are tape-base58's NEON kernels: decode_32 12.8 ns, encode_32 13.7 ns, decode_64 27.0 ns, encode_64 45.8 ns on an Apple M4, measured on both an Apple part and a server part (Google Axion, Neoverse V2) with matching shape.[23]
- The technique maps the alphabet through a single four-register table lookup (NEON vqtbl4), used directly for encode and inverted for decode.[1]
- faster-base58 reports the same class on an M5 Pro (32 B encode 11.8 ns / decode 13.4 ns) with NEON kernels and adds the subquadratic large-input path.[12]
- M4 and M5 Pro are different chips, so the two cannot be ranked against each other directly.[12][23]
- five8 has no aarch64 vector path[23], and the Go implementations ship scalar assembly on arm64.[6]

### Variable length / large inputs

- faster-base58 is the only surveyed implementation with a subquadratic-class large-input path (NTT/polynomial CRT): 1 MiB encode 35.4 ms / decode 24.9 ms on an M5 Pro, 4 MiB 169/123 ms, while the quadratic baselines are already at 15-18 ms for a 4 KiB encode (bs58 on the same machines).[12]
- At mid-size, base58-turbo decodes at ~0.87-1.01 GiB/s (32-128 B payloads) in fully safe Rust[18]; tape-base58's any-length codec folds a whole 64-byte block at a time and is capped at 4096 B by design[1]; and in Go, fluxrpc/base58 covers up to 1 MiB (1 KiB encode 11.6 us, 64 KiB decode 7.36 ms).[6]

## 5. Notes for this repository (Go)

- The surveyed Go implementations top out at AVX2 fixed-width kernels; NEON kernels, AVX-512/IFMA kernels and SIMD variable-length paths are all open gaps.[6][9]
- The algorithm to build on is the Firedancer matrix conversion — u32 words x precomputed constants into u64 limbs in radix 58^5, carry normalization, then 5-digit expansion — for which ClickHouse's `Base58.cpp` is a readable C++ reference covering both the scalar tables and the AVX2 kernels.[21]
- The x86_64 differentiator in late 2026 is AVX-512 IFMA + VBMI: braid58's decode64 7.46 GiB/s comes from an AVX-512 backend requiring F, DQ, BW, VL, IFMA and VBMI.[2][20]
- On arm64 the key primitives are vqtbl4-based four-register table lookups plus u64 multiplies; tape-base58's NEON kernels reach decode_32 12.8 ns on an M4.[1][23]
- Runtime CPU dispatch is effectively mandatory for deployed code — the Agave `x86-64-v2` build-flag story is the cautionary tale[23] — and in Go the established pattern is x/sys/cpu plus GOAMD64 levels (solana-go PR #479).[9]
- Batch APIs pay: braid58's x3 schedule cuts per-value encode time by 20-31%[20], and tape-base58's decode_32_batch handles 64 inputs in 549 ns.[23]
- Correctness culture in this space runs to differential tests against several independent codecs, fuzzing, and output verification before timing — braid58 verifies against Turbo/five8/Firedancer[20], fluxrpc cross-checks Bitcoin Core / bs58 / fd_base58 / five8 vectors[6], and faster-base58 adds Kani proofs, Miri and sanitizer fuzzing.[12]

## 6. Reliability and coverage caveats

- Almost all figures are the projects' own benchmarks, with different confidence tiers: braid58 validates outputs and compares in-harness against Base58 Turbo, five8 and Firedancer before timing[20]; tape-base58 publishes nine stamped machines, reproduction commands and four documented benchmarking traps[23]; and faster-base58 stamps the measurement date and source commit.[12]
- bsv58's headline figures are not independently verified and exceed cross-checked records set on stronger hardware.[5][20]
- braid58's SIMD builds perform no runtime CPU feature checks (compile-time selection only), which the project lists as a restriction.[2]
- This survey is based on public web search (English-language sources), not an exhaustive GitHub code search; no notable SIMD implementations were found for the JVM, Zig or Python ecosystems, and Wasm is covered by faster-base58's SIMD128 backends.[12]
- None of the surveyed implementations is constant-time — stated explicitly by braid58, base58-turbo and faster-base58, among others[2][12][18] — so none should be used where timing side channels matter, such as decoding secrets.

## Sources

[1] https://github.com/spool-labs/base58
[2] https://github.com/Rubenduburck/braid58
[3] https://crates.io/crates/braid58
[4] https://github.com/murphsicles/bsv58
[5] https://crates.io/crates/bsv58
[6] https://github.com/fluxrpc/base58
[7] https://github.com/WatchDG/rust-basekit
[8] https://github.com/unsafePtr/Base58Encoding
[9] https://github.com/solana-foundation/solana-go/pull/479
[10] https://github.com/hacer-bark/base58-turbo
[11] https://crates.io/crates/base58-turbo
[12] https://github.com/elichai/faster-base58
[13] https://crates.io/crates/five8
[14] https://fluxrpc.com/blog/base58-optimization-solana-rpc
[15] https://pkg.go.dev/github.com/fluxrpc/base58
[16] https://docs.rs/fd_bs58/latest/fd_bs58
[17] https://github.com/Rubenduburck/braid58/blob/main/BENCHMARKS.md
[18] https://docs.rs/crate/base58-turbo/latest
[19] https://github.com/seelabs/base58
[20] https://raw.githubusercontent.com/Rubenduburck/braid58/main/BENCHMARKS.md
[21] https://raw.githubusercontent.com/ClickHouse/ClickHouse/master/src/Common/Base58.cpp
[22] https://github.com/firedancer-io/firedancer/tree/main/src/ballet/base58
[23] https://github.com/spool-labs/base58/blob/main/BENCHMARKS.md
[24] https://github.com/mr-tron/base58
[25] https://fossies.org/dox/ClickHouse-26.8.32.14-lts/Base58_8cpp_source.html
