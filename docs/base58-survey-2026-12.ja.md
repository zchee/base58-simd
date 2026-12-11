# 最速Base58実装サーベイ (2026年12月)

調査日: 2026-12-11。
本書は docs/base58-survey-2026-12.md (英語版) の日本語訳である。引用番号 [n] は英語版と共通で、末尾のSources一覧を参照。

対象範囲: SIMDアクセラレーション (またはその他の手法で最先端) のbase58エンコード/デコードを提供する公開実装のうち、x86_64とaarch64 (arm64) をカバーするもの。
言語は問わない。
以下の性能数値はすべて、計測に使用されたマシン情報とともに元ソースからそのまま引用した。異なるマシンで計測された数値は直接比較できない。

## 概要

- 2026年における高速base58実装のほぼすべては、Jump CryptoのFiredancer `fd_base58` に由来する: 入力を32bitワードに分割し、各ワードを事前計算された変換定数でbase-58^5リンブ (u64) に変換し、桁上げ伝播で正規化し、各リンブを5桁のbase58数字に展開する。[21][22]
- x86_64とaarch64の両方を1つのコードベースでカバーする最有力実装は、`tape-base58` (Rust、NEON + AVX2 + AVX-512/VBMI、ランタイムディスパッチ)[1][23] と `faster-base58` (Rust、NEON + AVX2 + AVX-512F/IFMA + Wasm SIMD128、大入力向けにNTTベースの経路も持つ)[12] である。
- 固定長32/64バイト値におけるx86_64での計測値最速は `braid58` (C、IFMA + VBMI付きAVX-512): Threadripper PRO 9995WXでdecode64 7.46 GiB/s、decode32 5.08 GiB/s。[20]
- aarch64での最良計測値は `tape-base58` のNEONカーネルである (Apple M4でdecode_32 12.8 ns、encode_32 13.7 ns)[23]。`faster-base58` もM5 Proで同水準 (32 B encode 11.8 ns、decode 13.4 ns) を報告している。[12]
- 可変長・大入力では、`faster-base58` のNTT/多項式CRT変換が別格である: M5 Proでの4 MiB encodeは169 msで、2次的なコーデックはKiBスケールですでに秒〜分オーダーを要する。[12]
- Goでは、最新はAVX2固定長カーネルのみである (solana-go、fluxrpc/base58)。調査したGo実装のいずれもNEONやAVX-512カーネルを搭備していない。[6][9]

## 1. 支配的なアルゴリズム: Firedancer系譜

Firedancerの `fd_base58` (C、`src/ballet/base58/` 配下) は、58による多倍長除算を完全に排除している。[21][22]
入力はビッグエンディアン32bitワードのベクトルとして扱われ、各ワードはbase 58^5におけるその値の事前計算テーブルに掛けられ、u64リンブに累算され、基数58^5 (656,356,768) で正規化され、各リンブは5つのbase58数字に展開される。[21]
ClickHouseへの適応版 (`src/Common/Base58.cpp`、2026年にFiredancerから適応、ヘッダーにApache-2.0の帰属を保持) には、スカラー参照実装 — `enc_table_32` と `enc_table_64` の定数行列 (8x8と16x17のu32要素)、u32×u64乗算累算、`R1div = 656356768` (58^5) の正規化 — に加えて、固定長32/64バイト経路のAVX2カーネルと、u64パスと128bit乗算、キャンセルチェック用の作業量管理で構成される汎用デコーダーが含まれる。[21]

Firedancerのツリーには `fd_base58.c`、`fd_base58.h`、`fd_base58_avx.h` (AVX2ヘッダー、2023年3月から存在)、`fd_base58_tmpl.c`、ファザー、テストが含まれる。モジュールにAVX2ヘッダーはあるが、NEONの対応物はない。[22]

アルゴリズムの派生 (言語別):

- Rustポート: `five8` (fd_base58のRustポート)[13] と `fd_bs58` (「Jump CryptoのFiredancerリポジトリのオリジナルC実装に基づく」)[16]。
- Rust再実装: `tape-base58` (アルゴリズムを再利用、コードは含まず。Firedancer部分はApache-2.0)[1] と `basekit`[7]。
- Go: solana-goのbase58パッケージ (Firedancerの行列乗算のポートで、後にAVX2アセンブリカーネルを追加)[9]、および `fluxrpc/base58` (Firedancer/solana-go作業の拡張ポート)[6]。
- C++: ClickHouseの `Base58.cpp`[21]。
- C#/.NET: `unsafePtr/Base58Encoding` (58^5中間表現を持つFiredancer風の混合基数変換)[8]。

独立系のアプローチ:

- `seelabs/base58` (C++、XRP Ledger、2022): 古典的なスカラー技法 — u64に収まる最大の58のべきである58^10中間表現を通した変換に__int128乗算を使用する。参照実装比でencode約10倍、decode約15倍。SIMDではない。[19]
- `faster-base58` (Rust、2026): 乗算が支配的な大入力経路にNTT + 多項式CRT (3素数、base-58^5基数エンコーダー)。SIMDリーフはportable、NEON、AVX2、AVX-512F、Wasm SIMD128に対応。[12]
- `base58-turbo` (Rust、2026): 繰り返し正規化を伴うradix-58^2リンブ。スカラー最先端かつ100% safe Rust (braid58の比較表とそのREADMEによる特徴づけ)。[18][20]

## 2. 実装一覧

| 実装 | 言語 | ライセンス | x86_64 | aarch64 | 入力スコープ | 最新動向 |
|---|---|---|---|---|---|---|
| tape-base58 (spool-labs) | Rust | Apache-2.0[1] | AVX2、AVX-512/VBMI (ランタイムcpuid)[1] | NEON (vqtbl4ベース)[1] | 固定32/64 B + 任意長 (上限4096 B / 1パケット1232 B)[1] | v0.2.0、2026年9〜10月[1] |
| faster-base58 (elichai) | Rust | MIT OR Apache-2.0[12] | AVX2、AVX-512F/IFMAカーネル (ランタイムCPU選択)[12] | NEON[12] | 任意長 + 固定32/64 Bフレーム[12] | v0.2.1、2026-12-02[12] |
| braid58 (Rubenduburck) | C (+ Rust API) | MIT[2] | AVX2、AVX-512 (F/DQ/BW/VL/IFMA/VBMI、コンパイル時)[2] | なし — x86-64のみ[2] | 固定32/64 Bのみ[2] | v0.1.0、2026-08-16[2][3] |
| base58-turbo (hacer-bark) | Rust | 0BSD OR Apache-2.0[11][18] | スカラー (0.3.0では `unsafe-simd` フィーチャーでAVX2経路が存在)[20] | ポータブルスカラー | 任意長、主要アルファベットすべて[18] | v0.4.3、2026-12-07[11][18] |
| five8 | Rust | — | AVX2 (コンパイル時ディスパッチ)[13][23] | ベクタ経路なし[23] | 固定32/64 Bのみ[13] | v1.0.0[13] |
| fd_base58 (Firedancer) | C | Apache-2.0[1] | AVX2 (`fd_base58_avx.h`)[22] | ポータブルCのみ[22] | 固定32/64 B | 2023年からツリー内[22] |
| fd_bs58 | Rust | — | C実装のポート[16] | ポータブル | 固定32/64 B[16] | [16] |
| solana-go/base58 | Go (+ アセンブリ) | — | AVX2 (ランタイムx/sys/cpuまたはGOAMD64=v3)[9] | スカラー (NEONは明示的に先送り)[9] | 固定32/64 B[9] | PR #479、2026年8月マージ[9] |
| fluxrpc/base58 | Go (+ アセンブリ) | Apache-2.0 (改変部分はスコープ付きMIT)[6] | AVX2 (ランタイムCPUID)[6] | スカラー アセンブリのみ[6] | 固定32/64 B + 可変長[6][15] | v1.2.1、2026-10-07[6] |
| ClickHouse Base58 | C++ | Apache-2.0 (Firedancer帰属)[21] | AVX2 (コンパイルゲート `__AVX2__`)[21] | ポータブルスカラー[21] | 固定32/64 B高速経路 + 汎用デコード[21] | 本番環境 (26.8 LTS)[25] |
| Base58Encoding | C#/.NET | — | Vector256 (利用可能な最大幅)[8] | Vector128 (利用可能な最大幅)[8] | 固定32/64 B高速経路 + 汎用[8] | [8] |
| basekit (rust-basekit) | Rust | MIT OR Apache-2.0[7] | SSSE3 -> AVX2 -> AVX-512 -> VBMI (オプトインフィーチャー、ランタイムディスパッチ)[7] | NEON (base16/32/64でドキュメント済み、base58のNEONは未記載)[7] | base58を含む全ベース[7] | v0.7.0、2026-09[7] |
| bsv58 | Rust (`rust` ブランチ) | MIT[4] | AVX2と主張 (std::simd)[5] | NEONと主張[5] | Bitcoin SV専用[5] | v0.1.1、2025-11、mainブランチはZeta言語 (スカラー) に移行[4] |
| seelabs/base58 | C++ | — | スカラー (58^10 + __int128)[19] | ポータブルスカラー[19] | XRP Ledger | 2022年、単一コミット[19] |
| mr-tron/base58 | Go | — | スカラー (trezor-crypto由来)[24] | ポータブルスカラー[24] | 任意長 | 古典的ベースライン[24] |

## 3. ベンチマーク (各プロジェクトの報告値)

### 3.1 tape-base58 (Rust)、計測 2026-08-13

本節のtape-base58の数値はすべて、その `BENCHMARKS.md` による。[23]

固定長、AMD Ryzen 5 9600X (Zen 5)、`-Ctarget-cpu=x86-64-v2` (Agaveがビルドに使用するフラグ):[23]

| 操作 | tape | five8 | bs58 | five8比 | bs58比 |
|---|---|---|---|---|---|
| encode_32 | 19.1 ns | 39.2 ns | 676 ns | 2.1倍 | 35倍 |
| encode_64 | 22.9 ns | 106.3 ns | 2,914 ns | 4.6倍 | 127倍 |
| decode_32 | 15.4 ns | 36.1 ns | 248 ns | 2.3倍 | 16倍 |
| decode_64 | 21.5 ns | 94.1 ns | 944 ns | 4.4倍 | 44倍 |

固定長、Apple M4 (標準フラグ)。five8はaarch64ベクタ経路を持たないため、これはNEON対five8スカラーの比較である:[23]

| 操作 | tape | five8 | bs58 | five8比 | bs58比 |
|---|---|---|---|---|---|
| encode_32 | 13.7 ns | 32.0 ns | 1,024 ns | 2.3倍 | 74倍 |
| encode_64 | 45.8 ns | 110.9 ns | 3,339 ns | 2.4倍 | 73倍 |
| decode_32 | 12.8 ns | 32.8 ns | 409 ns | 2.6倍 | 32倍 |
| decode_64 | 27.0 ns | 99.4 ns | 1,339 ns | 3.7倍 | 50倍 |

ソース内のZen 3 (AVX2のみ) とEmerald Rapidsの行は、他のマイクロアーキテクチャでも同じマージンを裏付けている — decode_64は両AMDパートでfive8比4.4倍である。[23]

経路別 (Zen 5、標準フラグ、1つのバイナリで各経路をランタイムにピン留め):[23]

| 操作 | ポータブル | AVX2 | AVX-512 |
|---|---|---|---|
| encode_64 | 45.5 ns | 36.1 ns | 25.1 ns |
| decode_32 | 27.0 ns | 14.5 ns | 14.5 ns |
| decode_64 | 86.6 ns | 20.6 ns | 21.0 ns |
| encode_64_batch (64入力) | 3.40 us | 3.12 us | 2.65 us |
| decode_32_batch (64入力) | 1.47 us | 549 ns | 549 ns |
| decode_64_batch (64入力) | 5.12 us | 1.27 us | 1.29 us |

任意長コーデック: 1232バイトのトランザクションはM4で7.3 usでエンコードされる (`bs58` では1.41 ms)。変換が依然として2次的であるため、入力には上限がある — `alloc` フィーチャーで4096 B、同フィーチャーなしでは1パケット (1232 B)。[1]

方法論はこの分野で最も丁寧である: 日付・ツールチェーン・フラグを明記した9台のマシン、再現コマンド、そして4つの文書化された罠 — ランタイム対コンパイル時ディスパッチ、Agaveの `x86-64-v2` ビルドフラグ、7〜13%のビルド間分散、`-C target-cpu=native` がポータブル経路を自動ベクトル化すること。[23]
ランタイムディスパッチは設計上の特徴である: Agaveのバリデータービルドフラグの下ではfive8はスカラーにコンパイルされるが、tape-base58はcpuid経由でAVX-512に到達し続け、five8に対する2〜5倍のマージンはここに由来する。[1][23]
ルーティングは計測駆動である — 例えばZen 4はAVX-512を2パンプで実行するため、(そこでは15%速い) AVX2のキーエンコーダーが代わりに選択される。[1]

### 3.2 faster-base58 (Rust)、計測 2026-12-02

本節のfaster-base58の数値はすべて、計測日とソースコミットを明記したそのREADMEによる。[12]

Apple M5 Pro (Rust 1.99.1、AArch64)、`Auto` フィーチャーセット、呼び出し側出力を再利用したウォーム計測:[12]

| ペイロード | encode | decode | bs58 enc/dec | five8 enc/dec |
|---|---|---|---|---|
| 32 B | 11.9 ns | 13.5 ns | 797 ns / 328 ns | 31.4 ns / 32.2 ns |
| 64 B | 23.6 ns | 25.6 ns | 2.93 us / 1.16 us | 75.3 ns / 95.1 ns |
| 512 B | 1.55 us | 514 ns | 233 us / 77.2 us | — |
| 4 KiB | 39.6 us | 25.4 us | 15.2 ms / 5.05 ms | — |
| 64 KiB | 1.49 ms | 931 us | 3.91 s / 1.3 s | — |
| 1 MiB | 35.4 ms | 24.9 ms | — | — |
| 4 MiB | 169 ms | 123 ms | — | — |

AMD EPYC 9B45 (Zen 5)、ランタイムCPU選択付き汎用x86-64フラグ:[12]

| ペイロード | encode | decode | bs58 enc/dec | five8 enc/dec |
|---|---|---|---|---|
| 32 B | 30 ns | 23.9 ns | 900 ns / 321 ns | 54.7 ns / 48.6 ns |
| 64 B | 31.6 ns | 44.8 ns | 3.87 us / 1.24 us | 115 ns / 128 ns |
| 512 B | 1.58 us | 836 ns | 281 us / 93.4 us | — |
| 4 KiB | 53.3 us | 15.7 us | 18 ms / 5.87 ms | — |
| 64 KiB | 1.93 ms | 897 us | 4.61 s / 1.49 s | — |
| 1 MiB | 41.1 ms | 23.4 ms | — | — |
| 4 MiB | 192 ms | 115 ms | — | — |

オプションの `cache` フィーチャーはM5 Proで512 B encodeを586 ns、4 KiB encodeを28.8 usに改善し、最大約18.7 MiBの再利用可能テーブルを保持する。[12]
IFMAカーネルはx86-64にのみ存在し、`compact` フィーチャーはカーネル幅をコードサイズと引き換えにする。[12]
クレートはデフォルトで `no_std` で、内部ヒープゼロのモードとオプションのBase58Checkフィーチャーを持ち、MSRVはRust 1.95である。正確性インフラには差分テスト、サニタイザーおよびMiriファジング、Kani証明、OSS-Fuzz統合が含まれる。[12]

### 3.3 braid58 (C)

braid58のベンチマークデータはその `BENCHMARKS.md` にあり、計測前に比較対象との出力照合を行う。[17][20]

AMD Ryzen Threadripper PRO 9995WXでのネイティブスループット — CPU 31にピン留め、GCC 16.2.1、TSCは2.5 GHzで校正、100万呼び出し×15試行:[20]

| ターゲット | 操作 | 中央値ticks | Mcalls/s | GiB/s |
|---|---|---|---|---|
| AVX-512 | Encode32 | 26.49 | 94.38 | 2.813 |
| AVX-512 | Decode32 | 20.17 | 123.94 | 5.079 |
| AVX-512 | Encode64 | 83.54 | 29.93 | 1.784 |
| AVX-512 | Decode64 | 27.48 | 90.99 | 7.457 |
| AVX2 | Encode32 | 54.91 | 45.52 | 1.357 |
| AVX2 | Decode32 | 29.05 | 86.04 | 3.526 |
| AVX2 | Encode64 | 103.07 | 24.26 | 1.446 |
| AVX2 | Decode64 | 67.89 | 36.82 | 3.018 |

GiB/sはencodeではバイナリ入力バイト数、decodeではエンコード済み入力バイト数をカウントする。[20]

`unsafe-simd` AVX2経路 (`-C target-cpu=znver5`) でビルドしたBase58 Turbo 0.3.0との同一ランでは、braid58はdecode_32を38.9%、decode_64を16.6%上回り、encodeはラン間のばらつきの範囲内である。[20]
ペアのCriterionランでは、braid58 AVX2 Decode32は11.09 ns (3.70 GiB/s) 対Turbo 17.20 ns、braid58 AVX-512 Decode32は8.20 ns (5.00 GiB/s) に達し、Decode64は11.24 ns (7.29 GiB/s) である。[20]
Turboに対するゲート — Encode32で41.3%少ないticks、Decode32 48.0%、Encode64 13.2%、Decode64 67.1% — は計測前に出力を検証し、呼び出し順を交互にする。[20]
バッチエンコーダー: `braid58_encode_32x3` はAVX2で39.23 ticks/値 (単一値比31.1%削減)、AVX-512で22.33 ticks/値 (20.3%削減)。[20]
`make bench` はfive8 1.0.0およびFiredancer (コミット `e14b9929`) とも計測前に出力照合する。[20]

プロジェクトが明記する制限: 固定32/64バイト値のみ。コンパイル時ターゲット選択 — 「SIMDビルドはCPU機能をチェックしない」。x86-64 + GCC/Clangのみ。実行はデータ依存 (定数時間ではない)。独立したセキュリティ監査は未実施。[2]
アルゴリズムはradix-2^26の入力リンブと出力アキュムレータ `y_j = sum_i(x_i * M_ij)` を使用し、基数58^6 (AVX-512 Encode32) および58^5 (AVX2、Encode64) の桁上げ伝播で結合する。[2]

### 3.4 base58-turbo (Rust)

v0.4.3 (2026-12-07、crates.ioで公開) は100% safe Rustである — 現行READMEによれば、あらゆるフィーチャー/ターゲットの組み合わせで `#![forbid(unsafe_code)]` が無条件 — で、`no_std` 対応、主要アルファベットすべて (Bitcoin、Monero、Ripple、Flickr、カスタム) と、Moneroのブロックチャンク形式専用の `xmr` モジュールを備える。[11][18]
旧GitHubロケーション (github.com/hacer-bark/base58-turbo) は現在404を返す。プロジェクトは代わりにForgejoインスタンス (tee-git.com) でホストしている。[10][18]

AWS c8a.large (AMD EPYC 9R45、Zen 5) でのスループット、`cargo bench` 中央値:[18]

| ペイロード | encode | decode |
|---|---|---|
| 16 B | 528 MiB/s | 890 MiB/s |
| 32 B | 663 MiB/s | 868 MiB/s |
| 64 B | 757 MiB/s | 1,011 MiB/s |
| 128 B | 365 MiB/s | 958 MiB/s |

Turboはすべてのペイロードサイズで `bs58` と `base58` より80〜95%高速、decodeではfive8より高速 (32 Bで約25%、64 Bで約55%) で、encodeの結果は混在であると報告している。Moneroの `xmr` モジュールはencode 0.9〜1.5 GiB/s、decode 1.4〜2.4 GiB/s。[18]
MSRVはRust 1.87、ライセンスは0BSD OR Apache-2.0。[18]

歴史的注記: バージョン0.3.0は `unsafe-simd` AVX2経路を搭載していた (braid58のゲートでZen 5において最大2.38〜2.42 GiB/s decode32を計測)。0.4.x系はunsafeコードを完全に排除した。[18][20]

### 3.5 five8 (Rust)

v1.0.0はfd_base58のRustポートで、固定32/64バイト配列向けであり、Solanaエコシステムで広く使用されている (SDKがpubkeyの表示に使用)。[13][23]
AVX2搭載ラップトップ (`-C target-cpu=native`):[13]

| ベンチマーク | five8 | fd_bs58 | bs58-rs |
|---|---|---|---|
| decode_32 | 36 ns | 88 ns | 291 ns |
| decode_64 | 124 ns | 203 ns | 1,092 ns |
| encode_32 | 55 ns | 96 ns | 682 ns |
| encode_64 | 102 ns | 209 ns | 2,781 ns |

ディスパッチはコンパイル時のため、Agaveの `x86-64-v2` フラグではスカラーで動作し、aarch64ベクタ経路はない。[23]
tape-base58はそれらのデプロイフラグ下のx86でfive8比2〜5倍、five8がスカラーとなるM4で2.3〜3.7倍を計測している。[1][23]

### 3.6 Go: solana-goとfluxrpc/base58

solana-go PR #479 (2026年8月マージ) によれば、PR以前のパッケージはFiredancer行列乗算アルゴリズムをスカラー アセンブリの行列乗算で実行しており、現代的なサーバーコアでpubkey encodeは約105 ns、署名encodeは約370 nsであった。[9]
追加されたAVX2カーネルは4つの固定長経路をencode約60 ns・約90 nsに削減し、decodeは67 nsから19 ns (32 B)、291 nsから35 ns (64 B) とした。ランタイムはx/sysのCPU検出またはGOAMD64=v3でディスパッチされる。[9]
このPRはAVX2のみである — NEONカーネルは後続のPRに明示的に先送りされた。[9]

fluxrpc/base58 v1.2.1 (2026-10-07) はその作業を拡張し、fused/append APIと大幅に最適化された可変長コーデックを追加した。共通の32/64バイト入力はFiredancer風の行列乗算高速経路にディスパッチされる (ランタイムCPU検出でゲートされるamd64のAVX2アセンブリ、スカラー アセンブリおよび純Goフォールバック付き)。[6][15]
固定長、交互順13ランの中央値:[6]

| 操作 | solana-go/base58 | fluxrpc/base58 | 差 |
|---|---|---|---|
| Encode32 | 62.41 ns | 56.90 ns | 8.8%高速 |
| AppendEncode32 | 43.24 ns | 30.81 ns | 28.8%高速 |
| Decode32 | 23.33 ns | 19.55 ns | 16.2%高速 |
| Encode64 | 95.97 ns | 93.35 ns | 2.7%高速 |
| AppendEncode64 | 71.96 ns | 66.28 ns | 7.9%高速 |
| Decode64 | 38.15 ns | 30.48 ns | 20.1%高速 |

可変長、同一の決定論的入力に対する公開アロケーションAPI:[6]

| 入力 | solana-go enc/dec | fluxrpc enc/dec | 高速化 enc/dec |
|---|---|---|---|
| 128 B | 14.3 us / 13.2 us | 459 ns / 339 ns | 31倍 / 39倍 |
| 256 B | 54.0 us / 48.7 us | 1.21 us / 924 ns | 45倍 / 53倍 |
| 512 B | 233 us / 201 us | 3.46 us / 3.17 us | 67倍 / 63倍 |
| 1 KiB | 825 us / 746 us | 11.6 us / 10.5 us | 71倍 / 71倍 |
| 4 KiB | 14.4 ms / 11.7 ms | 151 us / 147 us | 96倍 / 80倍 |
| 16 KiB | 220 ms / 188 ms | 2.00 ms / 1.15 ms | 110倍 / 164倍 |
| 64 KiB | 3.40 s / 3.02 s | 16.1 ms / 7.36 ms | 211倍 / 410倍 |

AVX2カーネルはランタイムCPUIDでゲートされ、arm64はスカラー アセンブリのみ (NEONカーネルなし) である。正確性はBitcoin Core / bs58 / fd_base58 / five8のテストベクトルとファジングで相互検証されている。[6]
関連ブログ記事は同じ作業のCレベルでの記録である: Firedancer mainのencode_32 54.351 nsは36.067 nsへ、decode_32 83.894 nsは38.171 nsへと、行列変換へのAVX2カーネル追加によって改善された。[14]

mr-tron/base58は、アルゴリズムをtrezor-cryptoのbase58.cから適応した古典的な純Goスカラーベースラインのままである。[24]

### 3.7 その他のエコシステム

- ClickHouse (C++): AVX2固定長カーネルとu64+__int128パスの汎用デコーダーを持つFiredancerベースの `Base58.cpp` が現行リリース (26.8 LTS) に同梱されている — アルゴリズムへの本番環境での採用例である。[21][25]
- C#/.NET (`unsafePtr/Base58Encoding`): 58^5中間表現によるFiredancer風の混合基数変換。行列カーネルは利用可能な最大幅の `Vector256`/`Vector128` で高速化されスカラーフォールバックを持ち、SIMDによる先頭ゼロカウントも備える。32バイト入力のencodeで8.5倍、独自ベンチマークでSimpleBase比約2倍。[8]
- basekit (Rust): 複数ベースライブラリ (base16/32/58/64/85)。x86のSIMDレベルSSSE3〜AVX-512/VBMIをオプトインフィーチャーとランタイムディスパッチで提供し、NEONカーネルはbase16/32/64でドキュメント済みである。base58のNEONは未記載で、プロジェクトはaarch64のベンチマーク用ハードウェアを持たないと報告している。[7]
- basekitのv0.7.0は、base58のencodeで最大17倍、decodeで43倍の高速化を前バージョン比で主張している。[7]
- bsv58 (Rust、Bitcoin SV): i9-13900Kでencode 6.2 GB/s、decode 4.1 GB/sをstd::simdによるAVX2/NEONで主張している。[5]
- これらの数値は独立に検証されておらず、より強力なハードウェアでの最高の相互検証済み記録 — Threadripper PRO 9995WXでのbraid58のdecode32 5.08 GiB/s — を上回るため、注意して扱うべきである。[20]
- bsv58プロジェクトはMITライセンスであり、mainブランチはその後スカラーのみのコードの実験言語 (Zeta) に移行した。[4]
- seelabs/base58 (C++、XRP Ledger、2022): 58^10中間表現と__int128による、参照実装比でencode約10倍/decode約15倍 — SIMD以前の古典的なスカラー高速化である。[19]

## 4. アーキテクチャ別の結論

### x86_64

- 固定32/64バイト値の生の計測最大値はbraid58 AVX-512 (IFMA + VBMI) のものである: ネイティブ表でdecode64 7.46 GiB/s、decode32 5.08 GiB/s、encode32 2.81 GiB/s、Criterionランでdecode64 7.29 GiB/s。[20]
- 最良のデプロイ可能な選択肢は、ランタイムディスパッチとポータブルフォールバックを備えるものである: tape-base58 (利用可能ならAVX-512/VBMI、それ未満ではAVX2 — 例: Zen 5でdecode_64 20.6 ns)[23]、またはfaster-base58 (AVX-512F/IFMAカーネル、汎用x86-64フラグ下のEPYC 9B45で32 B decode 23.9 ns)。[12]
- AVX2のみのパート — Zen 3以前、またはVBMIなしのSkylake-SP (tape-base58のcpuidガードは正しくAVX2へ経路指定する) — では、参照点はbraid58 AVX2 decode32 3.53 GiB/s、tape AVX2 decode_32 14.5 ns、Turbo 0.3.0 AVX2 decode32 2.38 GiB/sである。[20][23]

### aarch64 (arm64)

- 最良の計測値はtape-base58のNEONカーネルである: Apple M4でdecode_32 12.8 ns、encode_32 13.7 ns、decode_64 27.0 ns、encode_64 45.8 ns。Appleパートとサーバーパート (Google Axion、Neoverse V2) の両方で同様の傾向が計測されている。[23]
- この技法は、アルファベットを1つの4レジスタテーブル検索 (NEON vqtbl4) でマップし、encodeには直接、decodeには反転して使用する。[1]
- faster-base58もNEONカーネルによりM5 Pro (32 B encode 11.8 ns / decode 13.4 ns) で同水準を報告しており、さらにサブ2次クラスの大入力経路を追加している。[12]
- M4とM5 Proは別チップであるため、両者を直接ランキングすることはできない。[12][23]
- five8はaarch64ベクタ経路を持たず[23]、Go実装はarm64でスカラー アセンブリを提供する。[6]

### 可変長 / 大入力

- faster-base58は、サブ2次クラスの大入力経路 (NTT/多項式CRT) を持つ調査対象内で唯一の実装である: M5 Proで1 MiB encode 35.4 ms / decode 24.9 ms、4 MiBで169/123 ms。一方、2次的ベースラインは4 KiB encodeで既に15〜18 msである (同じマシンでのbs58)。[12]
- 中サイズでは、base58-turboが完全にsafe Rustで32〜128 Bペイロードを約0.87〜1.01 GiB/sでdecodeする[18]。tape-base58の任意長コーデックは64バイトブロックをまとめて折りたたみ、設計上4096 Bの上限を設ける[1]。Goでは、fluxrpc/base58が最大1 MiBをカバーする (1 KiB encode 11.6 us、64 KiB decode 7.36 ms)。[6]

## 5. 本リポジトリ (Go) への指針

- 調査したGo実装の上限はAVX2固定長カーネルである。NEONカーネル、AVX-512/IFMAカーネル、可変長SIMD経路はすべて未開拓のギャップである。[6][9]
- ベースにすべきアルゴリズムはFiredancer行列変換である — u32ワード×事前計算定数で基数58^5のu64リンブへ、桁上げ正規化、そして5桁展開。ClickHouseの `Base58.cpp` は、スカラー定数テーブルとAVX2カーネルの両方をカバーする読みやすいC++参照実装である。[21]
- 2026年後半のx86_64における差別化要因はAVX-512 IFMA + VBMIである: braid58のdecode64 7.46 GiB/sは、F、DQ、BW、VL、IFMA、VBMIを要求するAVX-512バックエンドによる。[2][20]
- arm64で鍵となるプリミティブは、vqtbl4ベースの4レジスタテーブル検索とu64乗算である。tape-base58のNEONカーネルはM4でdecode_32 12.8 nsに達している。[1][23]
- ランタイムCPUディスパッチはデプロイ対象のコードでは事実上必須である — Agaveの `x86-64-v2` ビルドフラグの話がその戒めである[23] — そしてGoでは、x/sys/cpuとGOAMD64レベルの組み合わせが確立されたパターンである (solana-go PR #479)。[9]
- バッチAPIは効く: braid58のx3スケジュールは値あたりのencode時間を20〜31%削減し[20]、tape-base58のdecode_32_batchは64入力を549 nsで処理する。[23]
- この分野の正確性文化は、複数の独立したコーデックに対する差分テスト、ファジング、計測前の出力検証に及ぶ — braid58はTurbo/five8/Firedancerと照合し[20]、fluxrpcはBitcoin Core / bs58 / fd_base58 / five8のベクトルを相互検査し[6]、faster-base58はKani証明、Miri、サニタイザーファジングを追加している。[12]

## 6. 信頼性とカバレッジに関する注意

- 数値のほぼすべては各プロジェクト自身のベンチマークであり、信頼度に段差がある: braid58は計測前に出力を検証し、Base58 Turbo、five8、Firedancerとハーネス内で比較する[20]。tape-base58は日付・フラグを明記した9台のマシン、再現コマンド、4つの文書化された罠を公開する[23]。faster-base58は計測日とソースコミットを明記する。[12]
- bsv58の主要数値は独立に検証されておらず、より強力なハードウェアで樹立された相互検証済み記録を上回る。[5][20]
- braid58のSIMDビルドはランタイムのCPU機能チェックを行わない (コンパイル時選択のみ)。これはプロジェクトが制限として明記している。[2]
- 本調査は公開Web検索 (英語圏のソース) に基づいており、網羅的なGitHubコード検査ではない。JVM、Zig、Pythonエコシステムで顕著なSIMD実装は見つからず、Wasmはfaster-base58のSIMD128バックエンドがカバーする。[12]
- 調査対象の実装はいずれも定数時間ではない — braid58、base58-turbo、faster-base58などが明示的に述べている[2][12][18] — ため、秘密鍵のデコードのようなタイミングサイドチャネルが問題になる用途には、いずれも使用すべきでない。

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
