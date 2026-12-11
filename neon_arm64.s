// Copyright 2026 The base58-simd Authors.
// SPDX-License-Identifier: BSD-3-Clause

//go:build arm64 && goexperiment.simd

#include "textflag.h"

// Indexed NEON widening multiply / multiply-accumulate (vm MUST be in V0..V15):
//   UMULL  Vd.2D, Vn.2S, Vm.S[idx]
//   UMULL2 Vd.2D, Vn.4S, Vm.S[idx]
//   UMLAL  Vd.2D, Vn.2S, Vm.S[idx]
//   UMLAL2 Vd.2D, Vn.4S, Vm.S[idx]
#define UMULL_ELEM(vd, vn, vm, idx)  WORD $(0x2f80a000 | (((idx)&1)<<21) | ((((idx)>>1)&1)<<11) | ((vm)<<16) | ((vn)<<5) | (vd))
#define UMULL2_ELEM(vd, vn, vm, idx) WORD $(0x6f80a000 | (((idx)&1)<<21) | ((((idx)>>1)&1)<<11) | ((vm)<<16) | ((vn)<<5) | (vd))
#define UMLAL_ELEM(vd, vn, vm, idx)  WORD $(0x2f802000 | (((idx)&1)<<21) | ((((idx)>>1)&1)<<11) | ((vm)<<16) | ((vn)<<5) | (vd))
#define UMLAL2_ELEM(vd, vn, vm, idx) WORD $(0x6f802000 | (((idx)&1)<<21) | ((((idx)>>1)&1)<<11) | ((vm)<<16) | ((vn)<<5) | (vd))

// Indexed 4-lane 32-bit saturating doubling multiply high / multiply-subtract / multiply-add (vm MUST be in V0..V15):
//   SQDMULH Vd.4S, Vn.4S, Vm.S[idx]
//   MLS     Vd.4S, Vn.4S, Vm.S[idx]
//   MLA     Vd.4S, Vn.4S, Vm.S[idx]
#define SQDMULH_ELEM_4S(vd, vn, vm, idx) WORD $(0x4f80c000 | (((idx)&1)<<21) | ((((idx)>>1)&1)<<11) | ((vm)<<16) | ((vn)<<5) | (vd))
#define MLS_ELEM_4S(vd, vn, vm, idx)     WORD $(0x6f804000 | (((idx)&1)<<21) | ((((idx)>>1)&1)<<11) | ((vm)<<16) | ((vn)<<5) | (vd))
#define MLA_ELEM_4S(vd, vn, vm, idx)     WORD $(0x6f800000 | (((idx)&1)<<21) | ((((idx)>>1)&1)<<11) | ((vm)<<16) | ((vn)<<5) | (vd))

// Carry step: q = (x * 0x68b2c7ad1a016ab5) >> 92 = UMULH(x, R21) >> 28; prev += q; rem = x - q * R22
#define REDUCE_LIMB(rx, rprev, rrem, rq) \
	UMULH R21, rx, rq; \
	ADD   rq>>28, rprev, rprev; \
	LSR   $28, rq, rq; \
	MSUB  R22, rx, rq, rrem

// Extract 20 base-58 digits from two 4-limb vectors va.S4 and vb.S4 in parallel,
// using V14 = digitsMagic and V15 = digitsDiv, packing results into:
//   va -> [d0,d1,d2,d3] per lane, vqa0 -> [d4,0,0,0] per lane
//   vb -> [d0,d1,d2,d3] per lane, vqb0 -> [d4,0,0,0] per lane
// Scratch vectors: t0..t3 for va, u0..u3 for vb.
#define EXTRACT_40_DIGITS(va, Vva, Vqa0, vb, Vvb, Vqb0, t0, Vt0, t1, Vt1, t2, Vt2, t3, Vt3, u0, Vu0, u1, Vu1, u2, Vu2, u3, Vu3) \
	SQDMULH_ELEM_4S(t0, va, 14, 0); \
	SQDMULH_ELEM_4S(u0, vb, 14, 0); \
	VUSHR $22, Vt0.S4, Vt0.S4; \
	VUSHR $22, Vu0.S4, Vu0.S4; \
	MLS_ELEM_4S(va, t0, 15, 0); \
	MLS_ELEM_4S(vb, u0, 15, 0); \
	SQDMULH_ELEM_4S(t1, va, 14, 1); \
	SQDMULH_ELEM_4S(u1, vb, 14, 1); \
	VUSHR $10, Vt1.S4, Vt1.S4; \
	VUSHR $10, Vu1.S4, Vu1.S4; \
	MLS_ELEM_4S(va, t1, 15, 1); \
	MLS_ELEM_4S(vb, u1, 15, 1); \
	SQDMULH_ELEM_4S(t2, va, 14, 2); \
	SQDMULH_ELEM_4S(u2, vb, 14, 2); \
	MLS_ELEM_4S(va, t2, 15, 2); \
	MLS_ELEM_4S(vb, u2, 15, 2); \
	SQDMULH_ELEM_4S(t3, va, 14, 3); \
	SQDMULH_ELEM_4S(u3, vb, 14, 3); \
	MLS_ELEM_4S(va, t3, 15, 3); \
	MLS_ELEM_4S(vb, u3, 15, 3); \
	VMOV  Vva.B16, Vqa0.B16; \
	VMOV  Vvb.B16, Vqb0.B16; \
	VSLI  $8, Vt1.S4, Vt0.S4; \
	VSLI  $8, Vu1.S4, Vu0.S4; \
	VSLI  $8, Vt3.S4, Vt2.S4; \
	VSLI  $8, Vu3.S4, Vu2.S4; \
	VSLI  $16, Vt2.S4, Vt0.S4; \
	VSLI  $16, Vu2.S4, Vu0.S4; \
	VMOV  Vt0.B16, Vva.B16; \
	VMOV  Vu0.B16, Vvb.B16

// func encode32NEONAsm(dst *byte, src *[32]byte) int
TEXT ·encode32NEONAsm(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1

	// Load 32 bytes into GPRs (for branchless leading-zero byte count) and NEON V0, V1.
	LDP    (R1), (R2, R3)
	LDP    16(R1), (R4, R5)
	VLD1   (R1), [V0.B16, V1.B16]
	MOVWU  28(R1), R15
	VREV32 V0.B16, V0.B16
	VREV32 V1.B16, V1.B16
	REVW   R15, R15

	REV  R2, R2
	REV  R3, R3
	REV  R4, R4
	REV  R5, R5
	CLZ  R2, R2
	CLZ  R3, R3
	CLZ  R4, R4
	CLZ  R5, R5
	ADD  $64, R5, R6
	CMP  $64, R4
	CSEL EQ, R6, R4, R4
	ADD  $64, R4, R6
	CMP  $64, R3
	CSEL EQ, R6, R3, R3
	ADD  $64, R3, R6
	CMP  $64, R2
	CSEL EQ, R6, R2, R2
	LSR  $3, R2, R1 // R1 = inZeros (0..32)

	// Upper-triangular NEON widening MAC against neonConst.enc32 (+672).
	MOVD  $·neonConst(SB), R17
	FLDPQ 672(R17), (F8, F9)   // row 0
	FLDPQ 704(R17), (F10, F11) // row 1
	UMULL_ELEM(16, 8, 0, 0)
	UMULL2_ELEM(17, 8, 0, 0)
	UMULL_ELEM(18, 9, 0, 0)
	UMULL2_ELEM(19, 9, 0, 0)

	UMLAL_ELEM(16, 10, 0, 1)
	UMLAL2_ELEM(17, 10, 0, 1)
	UMLAL_ELEM(18, 11, 0, 1)
	UMLAL2_ELEM(19, 11, 0, 1)

	FLDPQ 736(R17), (F8, F9)   // row 2
	FLDPQ 768(R17), (F10, F11) // row 3
	UMLAL2_ELEM(17, 8, 0, 2)
	UMLAL_ELEM(18, 9, 0, 2)
	UMLAL2_ELEM(19, 9, 0, 2)

	UMLAL2_ELEM(17, 10, 0, 3)
	UMLAL_ELEM(18, 11, 0, 3)
	UMLAL2_ELEM(19, 11, 0, 3)

	FLDPQ 800(R17), (F8, F9)   // row 4 (F9 = cols 4..7)
	FLDPQ 832(R17), (F10, F11) // row 5 (F11 = cols 4..7)
	UMLAL_ELEM(18, 9, 1, 0)
	UMLAL2_ELEM(19, 9, 1, 0)
	UMLAL_ELEM(18, 11, 1, 1)
	UMLAL2_ELEM(19, 11, 1, 1)

	FLDPQ 864(R17), (F8, F9) // row 6 (F9 = cols 4..7)
	UMLAL2_ELEM(19, 9, 1, 2)

	// Extract I[1..8] and propagate carries k = 8..1 via exact UMULH magic multiply.
	VMOV V16.D[0], R7
	VMOV V16.D[1], R8
	VMOV V17.D[0], R9
	VMOV V17.D[1], R10
	VMOV V18.D[0], R11
	VMOV V18.D[1], R12
	VMOV V19.D[0], R13
	VMOV V19.D[1], R14
	ADD  R15, R14, R14 // I[8] += w[7]

	MOVD $0x68b2c7ad1a016ab5, R21
	MOVD $656356768, R22

	REDUCE_LIMB(R14, R13, R14, R23)
	REDUCE_LIMB(R13, R12, R13, R23)
	REDUCE_LIMB(R12, R11, R12, R23)
	REDUCE_LIMB(R11, R10, R11, R23)
	REDUCE_LIMB(R10, R9, R10, R23)
	REDUCE_LIMB(R9, R8, R9, R23)
	REDUCE_LIMB(R8, R7, R8, R23)
	UMULH R21, R7, R6
	LSR   $28, R6, R6
	MSUB  R22, R7, R6, R7

	// Pack limbs[0..3] into V0.S4 and limbs[4..7] into V2.S4.
	ORR  R7<<32, R6, R6
	ORR  R9<<32, R8, R8
	ORR  R11<<32, R10, R10
	ORR  R13<<32, R12, R12
	VMOV R6, V0.D[0]
	VMOV R8, V0.D[1]
	VMOV R10, V2.D[0]
	VMOV R12, V2.D[1]

	// Scalar extract limb 8 (R14) into V4.D[0] with 3 sentinel 0x01 bytes at 45..47.
	MOVD $795935355, R23
	MUL  R23, R14, R24
	LSR  $53, R24, R24
	MOVD $11316496, R25
	MSUB R25, R14, R24, R14

	MOVD $11270569, R23
	MUL  R23, R14, R26
	LSR  $41, R26, R26
	MOVD $195112, R25
	MSUB R25, R14, R26, R14
	ORR  R26<<8, R24, R24

	MOVD $319187, R23
	MUL  R23, R14, R26
	LSR  $30, R26, R26
	MOVD $3364, R25
	MSUB R25, R14, R26, R14
	ORR  R26<<16, R24, R24

	MOVD $565, R23
	MUL  R23, R14, R26
	LSR  $15, R26, R26
	MOVD $58, R25
	MSUB R25, R14, R26, R14
	ORR  R26<<24, R24, R24
	ORR  R14<<32, R24, R24
	MOVD $0x0101010000000000, R23
	ORR  R23, R24, R24
	VMOV R24, V4.D[0]

	// NEON extract 40 digits from V0 and V2 into [V0, V1, V2, V3].
	FLDPQ 160(R17), (F14, F15)
	EXTRACT_40_DIGITS(0, V0, V1, 2, V2, V3, 5, V5, 6, V6, 7, V7, 8, V8, 9, V9, 10, V10, 11, V11, 12, V12)

	// Gather contiguous raw[0..44] + sentinels into V16, V17, V18.
	FLDPQ 288(R17), (F5, F6) // encPerm0, encPerm1
	FLDPQ 320(R17), (F7, F8) // enc32Perm2
	VTBL  V5.B16, [V0.B16, V1.B16], V16.B16
	VTBL  V6.B16, [V0.B16, V1.B16, V2.B16, V3.B16], V17.B16
	VTBL  V7.B16, [V2.B16, V3.B16, V4.B16], V18.B16

	// Preload Alphabet into V28..V31 while counting rawZeros.
	FLDPQ 0(R17), (F28, F29)
	FLDPQ 32(R17), (F30, F31)
	FLDPQ 128(R17), (F24, F25) // iota16

	VCMTST V16.B16, V16.B16, V20.B16
	VCMTST V17.B16, V17.B16, V21.B16
	VCMTST V18.B16, V18.B16, V22.B16
	VSHRN  $4, V20.H8, V20.B8
	VSHRN2 $4, V21.H8, V20.B16
	VSHRN  $4, V22.H8, V22.B8

	VMOV V20.D[0], R8
	VMOV V20.D[1], R9
	VMOV V22.D[0], R10
	RBIT R8, R8
	RBIT R9, R9
	RBIT R10, R10
	CLZ  R8, R8
	CLZ  R9, R9
	CLZ  R10, R10
	ADD  $64, R10, R10
	CMP  $64, R9
	CSEL EQ, R10, R9, R9
	ADD  R9, R8, R10
	CMP  $64, R8
	CSEL EQ, R10, R8, R8
	LSR  $2, R8, R8  // R8 = rawZeros (1..45)
	SUB  R1, R8, R8  // R8 = skip = rawZeros - inZeros (1..13)
	MOVD $45, R9
	SUB  R8, R9, R9  // R9 = outLen = 45 - skip (32..44)

	// Shift raw by skip in registers, translate via 4-reg VTBL Alphabet, and store exact outLen bytes.
	VDUP R8, V23.B16
	VADD V24.B16, V23.B16, V23.B16
	VTBL V23.B16, [V16.B16, V17.B16], V0.B16
	VTBL V23.B16, [V17.B16, V18.B16], V1.B16
	VEXT $13, V18.B16, V17.B16, V2.B16

	VTBL V0.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V0.B16
	VTBL V1.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V1.B16
	VTBL V2.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V2.B16

	SUB  $16, R9, R10
	ADD  R10, R0, R10
	VST1 [V0.B16, V1.B16], (R0)
	VST1 [V2.B16], (R10)

	MOVD R9, ret+16(FP)
	RET

// func encode64NEONAsm(dst *byte, src *[64]byte) int
TEXT ·encode64NEONAsm(SB), NOSPLIT, $0-24
	MOVD dst+0(FP), R0
	MOVD src+8(FP), R1

	LDP    (R1), (R2, R3)
	LDP    16(R1), (R4, R5)
	LDP    32(R1), (R6, R7)
	LDP    48(R1), (R8, R9)
	VLD1   (R1), [V0.B16, V1.B16, V2.B16, V3.B16]
	VREV32 V0.B16, V0.B16
	VREV32 V1.B16, V1.B16
	VREV32 V2.B16, V2.B16
	VREV32 V3.B16, V3.B16

	REV  R2, R2
	REV  R3, R3
	REV  R4, R4
	REV  R5, R5
	REV  R6, R6
	REV  R7, R7
	REV  R8, R8
	REV  R9, R9
	CLZ  R2, R2
	CLZ  R3, R3
	CLZ  R4, R4
	CLZ  R5, R5
	CLZ  R6, R6
	CLZ  R7, R7
	CLZ  R8, R8
	CLZ  R9, R9
	ADD  $64, R9, R10
	CMP  $64, R8
	CSEL EQ, R10, R8, R8
	ADD  $64, R8, R10
	CMP  $64, R7
	CSEL EQ, R10, R7, R7
	ADD  $64, R7, R10
	CMP  $64, R6
	CSEL EQ, R10, R6, R6
	ADD  $64, R6, R10
	CMP  $64, R5
	CSEL EQ, R10, R5, R5
	ADD  $64, R5, R10
	CMP  $64, R4
	CSEL EQ, R10, R4, R4
	ADD  $64, R4, R10
	CMP  $64, R3
	CSEL EQ, R10, R3, R3
	ADD  $64, R3, R10
	CMP  $64, R2
	CSEL EQ, R10, R2, R2
	LSR  $3, R2, R1 // R1 = inZeros (0..64)

	MOVD $·neonConst(SB), R17
	ADD  $1120, R17, R16 // R16 = &neonConst.enc64

	// Pass 0 (rows 0..7)
	FLDPQ 0(R16), (F8, F9)
	FLDPQ 32(R16), (F10, F11)
	UMULL_ELEM(16, 8, 0, 0)
	UMULL2_ELEM(17, 8, 0, 0)
	UMULL_ELEM(18, 9, 0, 0)
	UMULL2_ELEM(19, 9, 0, 0)
	UMULL_ELEM(20, 10, 0, 0)
	UMULL2_ELEM(21, 10, 0, 0)
	UMULL_ELEM(22, 11, 0, 0)
	UMULL2_ELEM(23, 11, 0, 0)

	FLDPQ 64(R16), (F8, F9)
	FLDPQ 96(R16), (F10, F11)
	UMLAL_ELEM(16, 8, 0, 1)
	UMLAL2_ELEM(17, 8, 0, 1)
	UMLAL_ELEM(18, 9, 0, 1)
	UMLAL2_ELEM(19, 9, 0, 1)
	UMLAL_ELEM(20, 10, 0, 1)
	UMLAL2_ELEM(21, 10, 0, 1)
	UMLAL_ELEM(22, 11, 0, 1)
	UMLAL2_ELEM(23, 11, 0, 1)

	FLDPQ 128(R16), (F8, F9)
	FLDPQ 160(R16), (F10, F11)
	UMLAL2_ELEM(17, 8, 0, 2)
	UMLAL_ELEM(18, 9, 0, 2)
	UMLAL2_ELEM(19, 9, 0, 2)
	UMLAL_ELEM(20, 10, 0, 2)
	UMLAL2_ELEM(21, 10, 0, 2)
	UMLAL_ELEM(22, 11, 0, 2)
	UMLAL2_ELEM(23, 11, 0, 2)

	FLDPQ 192(R16), (F8, F9)
	FLDPQ 224(R16), (F10, F11)
	UMLAL2_ELEM(17, 8, 0, 3)
	UMLAL_ELEM(18, 9, 0, 3)
	UMLAL2_ELEM(19, 9, 0, 3)
	UMLAL_ELEM(20, 10, 0, 3)
	UMLAL2_ELEM(21, 10, 0, 3)
	UMLAL_ELEM(22, 11, 0, 3)
	UMLAL2_ELEM(23, 11, 0, 3)

	FLDPQ 256(R16), (F8, F9)
	FLDPQ 288(R16), (F10, F11)
	UMLAL_ELEM(18, 9, 1, 0)
	UMLAL2_ELEM(19, 9, 1, 0)
	UMLAL_ELEM(20, 10, 1, 0)
	UMLAL2_ELEM(21, 10, 1, 0)
	UMLAL_ELEM(22, 11, 1, 0)
	UMLAL2_ELEM(23, 11, 1, 0)

	FLDPQ 320(R16), (F8, F9)
	FLDPQ 352(R16), (F10, F11)
	UMLAL2_ELEM(19, 9, 1, 1)
	UMLAL_ELEM(20, 10, 1, 1)
	UMLAL2_ELEM(21, 10, 1, 1)
	UMLAL_ELEM(22, 11, 1, 1)
	UMLAL2_ELEM(23, 11, 1, 1)

	FLDPQ 384(R16), (F8, F9)
	FLDPQ 416(R16), (F10, F11)
	UMLAL2_ELEM(19, 9, 1, 2)
	UMLAL_ELEM(20, 10, 1, 2)
	UMLAL2_ELEM(21, 10, 1, 2)
	UMLAL_ELEM(22, 11, 1, 2)
	UMLAL2_ELEM(23, 11, 1, 2)

	FLDPQ 480(R16), (F10, F11) // row 7 cols 8..15
	UMLAL_ELEM(20, 10, 1, 3)
	UMLAL2_ELEM(21, 10, 1, 3)
	UMLAL_ELEM(22, 11, 1, 3)
	UMLAL2_ELEM(23, 11, 1, 3)

	// Intermediate reduction on I[16] (V23.D[1]) after Pass 0.
	MOVD $0x68b2c7ad1a016ab5, R21
	MOVD $656356768, R22
	VMOV V23.D[0], R2
	VMOV V23.D[1], R3
	REDUCE_LIMB(R3, R2, R3, R4)
	VMOV R2, V23.D[0]
	VMOV R3, V23.D[1]

	// Pass 1 (rows 8..14) + col16 across all 16 words in V24
	FLDPQ 544(R16), (F10, F11) // row 8 cols 8..15
	UMLAL_ELEM(20, 10, 2, 0)
	UMLAL2_ELEM(21, 10, 2, 0)
	UMLAL_ELEM(22, 11, 2, 0)
	UMLAL2_ELEM(23, 11, 2, 0)

	FLDPQ 608(R16), (F10, F11) // row 9 cols 8..15
	UMLAL2_ELEM(21, 10, 2, 1)
	UMLAL_ELEM(22, 11, 2, 1)
	UMLAL2_ELEM(23, 11, 2, 1)

	FLDPQ 672(R16), (F10, F11) // row 10 cols 8..15
	UMLAL2_ELEM(21, 10, 2, 2)
	UMLAL_ELEM(22, 11, 2, 2)
	UMLAL2_ELEM(23, 11, 2, 2)

	FLDPQ 736(R16), (F10, F11) // row 11 cols 8..15
	UMLAL_ELEM(22, 11, 2, 3)
	UMLAL2_ELEM(23, 11, 2, 3)

	FLDPQ 800(R16), (F10, F11) // row 12 cols 8..15
	UMLAL_ELEM(22, 11, 3, 0)
	UMLAL2_ELEM(23, 11, 3, 0)

	FLDPQ 864(R16), (F10, F11) // row 13 cols 8..15
	UMLAL2_ELEM(23, 11, 3, 1)

	FLDPQ 928(R16), (F10, F11) // row 14 cols 8..15
	UMLAL2_ELEM(23, 11, 3, 2)

	// Column 16 dot product -> I[17] in R20.
	FLDPQ   960(R16), (F8, F9)
	FLDPQ   992(R16), (F10, F11)
	VUMULL  V0.S2, V8.S2, V24.D2
	VUMLAL2 V0.S4, V8.S4, V24.D2
	VUMLAL  V1.S2, V9.S2, V24.D2
	VUMLAL2 V1.S4, V9.S4, V24.D2
	VUMLAL  V2.S2, V10.S2, V24.D2
	VUMLAL2 V2.S4, V10.S4, V24.D2
	VUMLAL  V3.S2, V11.S2, V24.D2
	VUMLAL2 V3.S4, V11.S4, V24.D2
	VMOV    V24.D[0], R20
	VMOV    V24.D[1], R23
	ADD     R23, R20, R20

	// Streaming carry propagation I[17] -> I[0], packing 4-limb groups into V0, V2, V4, V6
	// and keeping limb16 in R19, limb17 in R20.
	VMOV V23.D[0], R14 // I[15]
	VMOV V23.D[1], R15 // I[16]
	REDUCE_LIMB(R15, R14, R15, R23) // Pass-1 reduction on I[16]
	REDUCE_LIMB(R20, R15, R20, R23) // I[17] -> R20 = limb17, carry to I[16]
	REDUCE_LIMB(R15, R14, R19, R23) // I[16] -> R19 = limb16, carry to I[15]

	VMOV V22.D[0], R12 // I[13]
	VMOV V22.D[1], R13 // I[14]
	VMOV V21.D[0], R10 // I[11]
	VMOV V21.D[1], R11 // I[12]
	REDUCE_LIMB(R14, R13, R14, R23)
	REDUCE_LIMB(R13, R12, R13, R23)
	REDUCE_LIMB(R12, R11, R12, R23)
	REDUCE_LIMB(R11, R10, R11, R23) // R11..R14 = limbs[12..15]
	ORR  R12<<32, R11, R11
	ORR  R14<<32, R13, R13
	VMOV R11, V6.D[0]
	VMOV R13, V6.D[1]

	VMOV V20.D[0], R8 // I[9]
	VMOV V20.D[1], R9 // I[10]
	VMOV V19.D[0], R6 // I[7]
	VMOV V19.D[1], R7 // I[8]
	REDUCE_LIMB(R10, R9, R10, R23)
	REDUCE_LIMB(R9, R8, R9, R23)
	REDUCE_LIMB(R8, R7, R8, R23)
	REDUCE_LIMB(R7, R6, R7, R23) // R7..R10 = limbs[8..11]
	ORR  R8<<32, R7, R7
	ORR  R10<<32, R9, R9
	VMOV R7, V4.D[0]
	VMOV R9, V4.D[1]

	VMOV V18.D[0], R4 // I[5]
	VMOV V18.D[1], R5 // I[6]
	VMOV V17.D[0], R2 // I[3]
	VMOV V17.D[1], R3 // I[4]
	REDUCE_LIMB(R6, R5, R6, R23)
	REDUCE_LIMB(R5, R4, R5, R23)
	REDUCE_LIMB(R4, R3, R4, R23)
	REDUCE_LIMB(R3, R2, R3, R23) // R3..R6 = limbs[4..7]
	ORR  R4<<32, R3, R3
	ORR  R6<<32, R5, R5
	VMOV R3, V2.D[0]
	VMOV R5, V2.D[1]

	VMOV V16.D[0], R8 // I[1]
	VMOV V16.D[1], R9 // I[2]
	REDUCE_LIMB(R2, R9, R2, R23)
	REDUCE_LIMB(R9, R8, R9, R23)
	UMULH R21, R8, R7
	LSR   $28, R7, R7
	MSUB  R22, R8, R7, R8 // R7, R8, R9, R2 = limbs[0..3]
	ORR   R8<<32, R7, R7
	ORR   R2<<32, R9, R9
	VMOV  R7, V0.D[0]
	VMOV  R9, V0.D[1]

	// Scalar extract limb16 (R19 -> raw[80..84]) and limb17 (R20 -> raw[85..89]) + 6 sentinel 0x01s into V21.
	MOVD $795935355, R23
	MOVD $11316496, R25
	MUL  R23, R19, R2
	MUL  R23, R20, R3
	LSR  $53, R2, R2
	LSR  $53, R3, R3
	MSUB R25, R19, R2, R19
	MSUB R25, R20, R3, R20

	MOVD $11270569, R23
	MOVD $195112, R25
	MUL  R23, R19, R4
	MUL  R23, R20, R5
	LSR  $41, R4, R4
	LSR  $41, R5, R5
	MSUB R25, R19, R4, R19
	MSUB R25, R20, R5, R20
	ORR  R4<<8, R2, R2
	ORR  R5<<8, R3, R3

	MOVD $319187, R23
	MOVD $3364, R25
	MUL  R23, R19, R4
	MUL  R23, R20, R5
	LSR  $30, R4, R4
	LSR  $30, R5, R5
	MSUB R25, R19, R4, R19
	MSUB R25, R20, R5, R20
	ORR  R4<<16, R2, R2
	ORR  R5<<16, R3, R3

	MOVD $565, R23
	MOVD $58, R25
	MUL  R23, R19, R4
	MUL  R23, R20, R5
	LSR  $15, R4, R4
	LSR  $15, R5, R5
	MSUB R25, R19, R4, R19
	MSUB R25, R20, R5, R20
	ORR  R4<<24, R2, R2
	ORR  R19<<32, R2, R2  // R2 = d80..d84 (40 bits)
	ORR  R3<<40, R2, R2   // + d85..d87 (low 24 bits of R3 shifted by 40 -> bits 40..63)
	MOVD R5, R6
	ORR  R20<<8, R6, R6
	MOVD $0x0101010101010000, R23
	ORR  R23, R6, R6
	VMOV R2, V21.D[0]
	VMOV R6, V21.D[1]

	// NEON extract 80 digits from (V0, V2) -> [V0..V3] and (V4, V6) -> [V4..V7].
	FLDPQ 160(R17), (F14, F15)
	EXTRACT_40_DIGITS(0, V0, V1, 2, V2, V3, 8, V8, 9, V9, 10, V10, 11, V11, 12, V12, 13, V13, 22, V22, 23, V23)
	EXTRACT_40_DIGITS(4, V4, V5, 6, V6, V7, 8, V8, 9, V9, 10, V10, 11, V11, 12, V12, 13, V13, 22, V22, 23, V23)

	// Gather raw[0..79] into V16..V20 (V21 already holds raw[80..89] + 6 sentinels).
	FLDPQ 288(R17), (F8, F9)   // encPerm0, encPerm1
	FLDPQ 320(R17), (F10, F11) // F11 = enc64Perm2
	FLDPQ 352(R17), (F12, F13) // enc64Perm3, enc64Perm4
	VTBL  V8.B16, [V0.B16, V1.B16], V16.B16
	VTBL  V9.B16, [V0.B16, V1.B16, V2.B16, V3.B16], V17.B16
	VTBL  V11.B16, [V2.B16, V3.B16, V4.B16, V5.B16], V18.B16
	VTBL  V12.B16, [V4.B16, V5.B16, V6.B16, V7.B16], V19.B16
	VTBL  V13.B16, [V6.B16, V7.B16], V20.B16

	// Count rawZeros across V16..V21 (2..90).
	FLDPQ 0(R17), (F28, F29)
	FLDPQ 32(R17), (F30, F31)
	FLDPQ 128(R17), (F24, F25)

	VCMTST V16.B16, V16.B16, V0.B16
	VCMTST V17.B16, V17.B16, V1.B16
	VCMTST V18.B16, V18.B16, V2.B16
	VCMTST V19.B16, V19.B16, V3.B16
	VCMTST V20.B16, V20.B16, V4.B16
	VCMTST V21.B16, V21.B16, V5.B16
	VSHRN  $4, V0.H8, V0.B8
	VSHRN2 $4, V1.H8, V0.B16
	VSHRN  $4, V2.H8, V2.B8
	VSHRN2 $4, V3.H8, V2.B16
	VSHRN  $4, V4.H8, V4.B8
	VSHRN2 $4, V5.H8, V4.B16

	VMOV V0.D[0], R2
	VMOV V0.D[1], R3
	VMOV V2.D[0], R4
	VMOV V2.D[1], R5
	VMOV V4.D[0], R6
	VMOV V4.D[1], R7
	RBIT R2, R2
	RBIT R3, R3
	RBIT R4, R4
	RBIT R5, R5
	RBIT R6, R6
	RBIT R7, R7
	CLZ  R2, R2
	CLZ  R3, R3
	CLZ  R4, R4
	CLZ  R5, R5
	CLZ  R6, R6
	CLZ  R7, R7
	ADD  $64, R7, R8
	CMP  $64, R6
	CSEL EQ, R8, R6, R6
	ADD  $64, R6, R8
	CMP  $64, R5
	CSEL EQ, R8, R5, R5
	ADD  $64, R5, R8
	CMP  $64, R4
	CSEL EQ, R8, R4, R4
	ADD  $64, R4, R8
	CMP  $64, R3
	CSEL EQ, R8, R3, R3
	ADD  R3, R2, R8
	CMP  $64, R2
	CSEL EQ, R8, R2, R2
	LSR  $2, R2, R2 // R2 = rawZeros (2..90)
	SUB  R1, R2, R2 // R2 = skip = rawZeros - inZeros (2..26)
	MOVD $90, R9
	SUB  R2, R9, R9 // R9 = outLen = 90 - skip (64..88)

	// Shift V16..V21 by skip (2..26) via 3-reg VTBL + 2 fixed VEXTs, translate to ASCII, and store.
	VDUP R2, V23.B16
	VADD V24.B16, V23.B16, V23.B16
	VTBL V23.B16, [V16.B16, V17.B16, V18.B16], V0.B16
	VTBL V23.B16, [V17.B16, V18.B16, V19.B16], V1.B16
	VTBL V23.B16, [V18.B16, V19.B16, V20.B16], V2.B16
	VTBL V23.B16, [V19.B16, V20.B16, V21.B16], V3.B16
	VEXT $10, V20.B16, V19.B16, V4.B16
	VEXT $10, V21.B16, V20.B16, V5.B16

	VTBL V0.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V0.B16
	VTBL V1.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V1.B16
	VTBL V2.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V2.B16
	VTBL V3.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V3.B16
	VTBL V4.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V4.B16
	VTBL V5.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V5.B16

	SUB  $32, R9, R10
	ADD  R10, R0, R10
	VST1 [V0.B16, V1.B16, V2.B16, V3.B16], (R0)
	VST1 [V4.B16, V5.B16], (R10)

	MOVD R9, ret+16(FP)
	RET

// func decode32NEONAsm(out *[32]byte, s string) int
TEXT ·decode32NEONAsm(SB), NOSPLIT, $0-32
	MOVD out+0(FP), R0
	MOVD s_base+8(FP), R1
	MOVD s_len+16(FP), R2

	SUB  $32, R2, R3 // rem = n - 32
	CMP  $12, R3
	BHI  dec32_err_len

	MOVD  $·neonConst(SB), R17
	VLD1  (R1), [V2.B16]
	ADD   R3, R1, R4
	VLD1  (R4), [V4.B16, V5.B16]
	FLDPQ 224(R17), (F1, F6)   // V1 = vecOnes0
	FLDPQ 128(R17), (F24, F25) // V24 = iota16
	VDUP  R3, V23.B16
	VADD  V24.B16, V23.B16, V23.B16
	VTBL  V23.B16, [V1.B16, V2.B16], V3.B16

	// 3-instruction VTBX ASCII -> Base58 decode + full 0..255 validation on V3, V4, V5 -> V0, V1, V2.
	FLDPQ 64(R17), (F28, F29)
	FLDPQ 96(R17), (F30, F31)
	FLDPQ 192(R17), (F26, F27) // V26 = 0x31, V27 = 0x41

	VSUB V26.B16, V3.B16, V6.B16
	VSUB V27.B16, V3.B16, V0.B16
	VSUB V26.B16, V4.B16, V7.B16
	VSUB V27.B16, V4.B16, V1.B16
	VSUB V26.B16, V5.B16, V8.B16
	VSUB V27.B16, V5.B16, V2.B16
	VTBX V6.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V0.B16
	VTBX V7.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V1.B16
	VTBX V8.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V2.B16

	VUMAX  V0.B16, V1.B16, V6.B16
	VUMAX  V2.B16, V6.B16, V6.B16
	VUMAXV V6.B16, V6
	VMOV   V6.D[0], R5
	CMP    $58, R5
	BHS    dec32_err_char

	// Count leading '1's: zeros = lz48 + n - 48.
	VCMTST V0.B16, V0.B16, V6.B16
	VCMTST V1.B16, V1.B16, V7.B16
	VCMTST V2.B16, V2.B16, V8.B16
	VSHRN  $4, V6.H8, V6.B8
	VSHRN2 $4, V7.H8, V6.B16
	VSHRN  $4, V8.H8, V8.B8
	VMOV   V6.D[0], R6
	VMOV   V6.D[1], R7
	VMOV   V8.D[0], R8
	RBIT   R6, R6
	RBIT   R7, R7
	RBIT   R8, R8
	CLZ    R6, R6
	CLZ    R7, R7
	CLZ    R8, R8
	ADD    $64, R8, R8
	CMP    $64, R7
	CSEL   EQ, R8, R7, R7
	ADD    R7, R6, R8
	CMP    $64, R6
	CSEL   EQ, R8, R6, R6
	LSR    $2, R6, R6
	ADD    R2, R6, R6
	SUB    $48, R6, R6 // R6 = zeros
	CMP    R2, R6
	BEQ    dec32_all_zeros
	CMP    $32, R6
	BHS    dec32_err_len

	// Scalar pack limb 8 (bytes 43..47 = V2.D[1] bits 24..63).
	VMOV V2.D[1], R9
	MOVD $58, R10
	LSR  $24, R9, R9
	AND  $0xff, R9, R11
	LSR  $8, R9, R9
	AND  $0xff, R9, R12
	MADD R10, R12, R11, R11
	LSR  $8, R9, R9
	AND  $0xff, R9, R12
	MADD R10, R12, R11, R11
	LSR  $8, R9, R9
	AND  $0xff, R9, R12
	MADD R10, R12, R11, R11
	LSR  $8, R9, R12
	MADD R10, R12, R11, R15 // R15 = limbs[8]

	// NEON pack limbs[0..3] -> V3.S4 and limbs[4..7] -> V4.S4.
	FLDPQ 160(R17), (F14, F15) // V15.S[1] = 195112
	FLDPQ 256(R17), (F24, F25) // V24 = vec58B, V25 = vec58H
	FLDPQ 384(R17), (F6, F7)
	FLDPQ 416(R17), (F8, F9)
	FLDPQ 448(R17), (F10, F11)

	VTBL    V6.B8, [V0.B16, V1.B16], V12.B8
	VTBL    V7.B16, [V0.B16, V1.B16], V13.B16
	VTBL    V8.B16, [V0.B16, V1.B16], V3.B16
	VUMLAL  V24.B8, V12.B8, V13.H8
	VUMLAL2 V25.H8, V13.H8, V3.S4
	VUXTL   V13.H4, V12.S4
	MLA_ELEM_4S(3, 12, 15, 1)

	VTBL    V9.B8, [V1.B16, V2.B16], V12.B8
	VTBL    V10.B16, [V1.B16, V2.B16], V13.B16
	VTBL    V11.B16, [V1.B16, V2.B16], V4.B16
	VUMLAL  V24.B8, V12.B8, V13.H8
	VUMLAL2 V25.H8, V13.H8, V4.S4
	VUXTL   V13.H4, V12.S4
	MLA_ELEM_4S(4, 12, 15, 1)

	VMOV V4.D[1], R14
	LSR  $32, R14, R14 // R14 = limbs[7]
	MOVD $656356768, R10
	MADD R10, R15, R14, R15 // R15 = limbs[7]*radixB + limbs[8]

	// Upper-triangular NEON widening MAC against neonConst.dec32 (+896).
	ADD   $896, R17, R16
	FLDPQ 0(R16), (F8, F9)
	FLDPQ 32(R16), (F10, F11)
	UMULL_ELEM(16, 8, 3, 0)
	UMULL2_ELEM(17, 8, 3, 0)
	UMULL_ELEM(18, 9, 3, 0)
	UMULL2_ELEM(19, 9, 3, 0)

	UMLAL_ELEM(16, 10, 3, 1)
	UMLAL2_ELEM(17, 10, 3, 1)
	UMLAL_ELEM(18, 11, 3, 1)
	UMLAL2_ELEM(19, 11, 3, 1)

	FLDPQ 64(R16), (F8, F9)
	FLDPQ 96(R16), (F10, F11)
	UMLAL2_ELEM(17, 8, 3, 2)
	UMLAL_ELEM(18, 9, 3, 2)
	UMLAL2_ELEM(19, 9, 3, 2)

	UMLAL2_ELEM(17, 10, 3, 3)
	UMLAL_ELEM(18, 11, 3, 3)
	UMLAL2_ELEM(19, 11, 3, 3)

	FLDPQ 128(R16), (F8, F9)
	FLDPQ 160(R16), (F10, F11)
	UMLAL_ELEM(18, 9, 4, 0)
	UMLAL2_ELEM(19, 9, 4, 0)
	UMLAL_ELEM(18, 11, 4, 1)
	UMLAL2_ELEM(19, 11, 4, 1)

	FLDPQ 192(R16), (F8, F9)
	UMLAL2_ELEM(19, 9, 4, 2)

	// Base-2^32 carry chain + overflow & canonical leading-zero check.
	VMOV V16.D[0], R7
	VMOV V16.D[1], R8
	VMOV V17.D[0], R9
	VMOV V17.D[1], R10
	VMOV V18.D[0], R11
	VMOV V18.D[1], R12
	VMOV V19.D[0], R13
	VMOV V19.D[1], R14
	ADD  R15, R14, R14

	ADD  R14>>32, R13, R13
	ADD  R13>>32, R12, R12
	ADD  R12>>32, R11, R11
	ADD  R11>>32, R10, R10
	ADD  R10>>32, R9, R9
	ADD  R9>>32, R8, R8
	ADD  R8>>32, R7, R7
	LSR  $32, R7, R15
	CBNZ R15, dec32_err_overflow

	MOVWU R8, R8
	ORR   R7<<32, R8, R7
	MOVWU R10, R10
	ORR   R9<<32, R10, R9
	MOVWU R12, R12
	ORR   R11<<32, R12, R11
	MOVWU R14, R14
	ORR   R13<<32, R14, R13

	CLZ  R7, R8
	CLZ  R9, R10
	CLZ  R11, R12
	CLZ  R13, R14
	ADD  $64, R14, R15
	CMP  $64, R12
	CSEL EQ, R15, R12, R12
	ADD  $64, R12, R15
	CMP  $64, R10
	CSEL EQ, R15, R10, R10
	ADD  $64, R10, R15
	CMP  $64, R8
	CSEL EQ, R15, R8, R8
	LSR  $3, R8, R8 // R8 = outZeros
	CMP  R6, R8
	BLO  dec32_err_overflow
	BHI  dec32_err_len

	REV  R7, R7
	REV  R9, R9
	REV  R11, R11
	REV  R13, R13
	STP  (R7, R9), (R0)
	STP  (R11, R13), 16(R0)
	MOVD ZR, ret+24(FP)
	RET

dec32_all_zeros:
	CMP  $32, R2
	BNE  dec32_err_len
	STP  (ZR, ZR), (R0)
	STP  (ZR, ZR), 16(R0)
	MOVD ZR, ret+24(FP)
	RET

dec32_err_len:
	MOVD $1, R0
	MOVD R0, ret+24(FP)
	RET

dec32_err_overflow:
	MOVD $2, R0
	MOVD R0, ret+24(FP)
	RET

dec32_err_char:
	MOVD $3, R0
	MOVD R0, ret+24(FP)
	RET

// func decode64NEONAsm(out *[64]byte, s string) int
TEXT ·decode64NEONAsm(SB), NOSPLIT, $0-32
	MOVD out+0(FP), R0
	MOVD s_base+8(FP), R1
	MOVD s_len+16(FP), R2

	SUB  $64, R2, R3 // rem = n - 64
	CMP  $24, R3
	BHI  dec64_err_len

	MOVD  $·neonConst(SB), R17
	FLDPQ 224(R17), (F0, F1)   // V0, V1 = '1'
	VLD1  (R1), [V2.B16, V3.B16]
	ADD   R3, R1, R4
	VLD1  (R4), [V12.B16, V13.B16, V14.B16, V15.B16]
	FLDPQ 128(R17), (F24, F25) // iota16, iota16Plus16
	VDUP  R3, V23.B16
	VADD  V24.B16, V23.B16, V24.B16
	VADD  V25.B16, V23.B16, V25.B16
	VTBL  V24.B16, [V0.B16, V1.B16, V2.B16, V3.B16], V10.B16
	VTBL  V25.B16, [V0.B16, V1.B16, V2.B16, V3.B16], V11.B16

	// Decode & validate 96 right-aligned ASCII bytes in V10..V15 -> V0..V5.
	FLDPQ 64(R17), (F28, F29)
	FLDPQ 96(R17), (F30, F31)
	FLDPQ 192(R17), (F26, F27)

	VSUB V26.B16, V10.B16, V16.B16
	VSUB V27.B16, V10.B16, V0.B16
	VSUB V26.B16, V11.B16, V17.B16
	VSUB V27.B16, V11.B16, V1.B16
	VSUB V26.B16, V12.B16, V18.B16
	VSUB V27.B16, V12.B16, V2.B16
	VSUB V26.B16, V13.B16, V19.B16
	VSUB V27.B16, V13.B16, V3.B16
	VSUB V26.B16, V14.B16, V20.B16
	VSUB V27.B16, V14.B16, V4.B16
	VSUB V26.B16, V15.B16, V21.B16
	VSUB V27.B16, V15.B16, V5.B16

	VTBX V16.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V0.B16
	VTBX V17.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V1.B16
	VTBX V18.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V2.B16
	VTBX V19.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V3.B16
	VTBX V20.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V4.B16
	VTBX V21.B16, [V28.B16, V29.B16, V30.B16, V31.B16], V5.B16

	VUMAX  V0.B16, V1.B16, V16.B16
	VUMAX  V2.B16, V3.B16, V17.B16
	VUMAX  V4.B16, V5.B16, V18.B16
	VUMAX  V16.B16, V17.B16, V16.B16
	VUMAX  V18.B16, V16.B16, V16.B16
	VUMAXV V16.B16, V16
	VMOV   V16.D[0], R5
	CMP    $58, R5
	BHS    dec64_err_char

	// Count leading '1's: zeros = lz96 + n - 96 (in R6).
	VCMTST V0.B16, V0.B16, V16.B16
	VCMTST V1.B16, V1.B16, V17.B16
	VCMTST V2.B16, V2.B16, V18.B16
	VCMTST V3.B16, V3.B16, V19.B16
	VCMTST V4.B16, V4.B16, V20.B16
	VCMTST V5.B16, V5.B16, V21.B16
	VSHRN  $4, V16.H8, V16.B8
	VSHRN2 $4, V17.H8, V16.B16
	VSHRN  $4, V18.H8, V18.B8
	VSHRN2 $4, V19.H8, V18.B16
	VSHRN  $4, V20.H8, V20.B8
	VSHRN2 $4, V21.H8, V20.B16

	VMOV V16.D[0], R6
	VMOV V16.D[1], R7
	VMOV V18.D[0], R8
	VMOV V18.D[1], R9
	VMOV V20.D[0], R10
	VMOV V20.D[1], R11
	RBIT R6, R6
	RBIT R7, R7
	RBIT R8, R8
	RBIT R9, R9
	RBIT R10, R10
	RBIT R11, R11
	CLZ  R6, R6
	CLZ  R7, R7
	CLZ  R8, R8
	CLZ  R9, R9
	CLZ  R10, R10
	CLZ  R11, R11
	ADD  $64, R11, R12
	CMP  $64, R10
	CSEL EQ, R12, R10, R10
	ADD  $64, R10, R12
	CMP  $64, R9
	CSEL EQ, R12, R9, R9
	ADD  $64, R9, R12
	CMP  $64, R8
	CSEL EQ, R12, R8, R8
	ADD  $64, R8, R12
	CMP  $64, R7
	CSEL EQ, R12, R7, R7
	ADD  R7, R6, R12
	CMP  $64, R6
	CSEL EQ, R12, R6, R6
	LSR  $2, R6, R6
	ADD  R2, R6, R6
	SUB  $96, R6, R6 // R6 = zeros
	CMP  R2, R6
	BEQ  dec64_all_zeros
	CMP  $64, R6
	BHS  dec64_err_len

	// Scalar pack limb 16 (V5 bytes 6..10) and limb 17 (V5 bytes 11..15) -> R19 = limb16*radixB + limb17.
	VMOV V5.D[0], R8
	VMOV V5.D[1], R9
	MOVD $58, R10
	LSR  $48, R8, R8
	AND  $0xff, R8, R11
	LSR  $8, R8, R12
	MADD R10, R12, R11, R11
	AND  $0xff, R9, R12
	MADD R10, R12, R11, R11
	LSR  $8, R9, R12
	AND  $0xff, R12, R12
	MADD R10, R12, R11, R11
	LSR  $16, R9, R12
	AND  $0xff, R12, R12
	MADD R10, R12, R11, R14 // R14 = limb 16

	LSR  $24, R9, R9
	AND  $0xff, R9, R11
	LSR  $8, R9, R9
	AND  $0xff, R9, R12
	MADD R10, R12, R11, R11
	LSR  $8, R9, R9
	AND  $0xff, R9, R12
	MADD R10, R12, R11, R11
	LSR  $8, R9, R9
	AND  $0xff, R9, R12
	MADD R10, R12, R11, R11
	LSR  $8, R9, R12
	MADD R10, R12, R11, R15 // R15 = limb 17
	MOVD $656356768, R10
	MADD R10, R15, R14, R19 // R19 = limb16*radixB + limb17

	// NEON pack 16 limbs (V0..V5 -> V24..V27 -> V0..V3).
	FLDPQ 160(R17), (F14, F15) // V15.S[1] = 195112
	FLDPQ 256(R17), (F28, F29) // V28 = vec58B, V29 = vec58H
	FLDPQ 480(R17), (F6, F7)   // off6
	FLDPQ 512(R17), (F8, F9)
	FLDPQ 544(R17), (F10, F11) // off10

	VTBL    V6.B8, [V0.B16, V1.B16], V12.B8
	VTBL    V7.B16, [V0.B16, V1.B16], V13.B16
	VTBL    V8.B16, [V0.B16, V1.B16], V24.B16
	VUMLAL  V28.B8, V12.B8, V13.H8
	VUMLAL2 V29.H8, V13.H8, V24.S4
	VUXTL   V13.H4, V12.S4
	MLA_ELEM_4S(24, 12, 15, 1)

	VTBL    V9.B8, [V1.B16, V2.B16], V12.B8
	VTBL    V10.B16, [V1.B16, V2.B16], V13.B16
	VTBL    V11.B16, [V1.B16, V2.B16], V25.B16
	VUMLAL  V28.B8, V12.B8, V13.H8
	VUMLAL2 V29.H8, V13.H8, V25.S4
	VUXTL   V13.H4, V12.S4
	MLA_ELEM_4S(25, 12, 15, 1)

	FLDPQ 576(R17), (F6, F7)   // off14
	FLDPQ 608(R17), (F8, F9)
	FLDPQ 640(R17), (F10, F11) // off2

	VTBL    V6.B8, [V2.B16, V3.B16, V4.B16], V12.B8
	VTBL    V7.B16, [V2.B16, V3.B16, V4.B16], V13.B16
	VTBL    V8.B16, [V2.B16, V3.B16, V4.B16], V26.B16
	VUMLAL  V28.B8, V12.B8, V13.H8
	VUMLAL2 V29.H8, V13.H8, V26.S4
	VUXTL   V13.H4, V12.S4
	MLA_ELEM_4S(26, 12, 15, 1)

	VTBL    V9.B8, [V4.B16, V5.B16], V12.B8
	VTBL    V10.B16, [V4.B16, V5.B16], V13.B16
	VTBL    V11.B16, [V4.B16, V5.B16], V27.B16
	VUMLAL  V28.B8, V12.B8, V13.H8
	VUMLAL2 V29.H8, V13.H8, V27.S4
	VUXTL   V13.H4, V12.S4
	MLA_ELEM_4S(27, 12, 15, 1)

	VMOV V24.B16, V0.B16
	VMOV V25.B16, V1.B16
	VMOV V26.B16, V2.B16
	VMOV V27.B16, V3.B16

	// Upper-triangular NEON widening MAC against neonConst.dec64 (+2144) -> V16..V23.
	ADD $2144, R17, R16

	// Row 0: active [0..6]
	FLDPQ 0(R16), (F8, F9)
	FLDPQ 32(R16), (F10, F11)
	UMULL_ELEM(16, 8, 0, 0)
	UMULL2_ELEM(17, 8, 0, 0)
	UMULL_ELEM(18, 9, 0, 0)
	UMULL2_ELEM(19, 9, 0, 0)
	UMULL_ELEM(20, 10, 0, 0)
	UMULL2_ELEM(21, 10, 0, 0)
	UMULL_ELEM(22, 11, 0, 0)

	// Row 1: active [0..6]
	FLDPQ 64(R16), (F8, F9)
	FLDPQ 96(R16), (F10, F11)
	UMLAL_ELEM(16, 8, 0, 1)
	UMLAL2_ELEM(17, 8, 0, 1)
	UMLAL_ELEM(18, 9, 0, 1)
	UMLAL2_ELEM(19, 9, 0, 1)
	UMLAL_ELEM(20, 10, 0, 1)
	UMLAL2_ELEM(21, 10, 0, 1)
	UMLAL_ELEM(22, 11, 0, 1)

	// Row 2: active [1..6]
	FLDPQ 128(R16), (F8, F9)
	FLDPQ 160(R16), (F10, F11)
	UMLAL2_ELEM(17, 8, 0, 2)
	UMLAL_ELEM(18, 9, 0, 2)
	UMLAL2_ELEM(19, 9, 0, 2)
	UMLAL_ELEM(20, 10, 0, 2)
	UMLAL2_ELEM(21, 10, 0, 2)
	UMLAL_ELEM(22, 11, 0, 2)

	// Row 3: active [1..6]
	FLDPQ 192(R16), (F8, F9)
	FLDPQ 224(R16), (F10, F11)
	UMLAL2_ELEM(17, 8, 0, 3)
	UMLAL_ELEM(18, 9, 0, 3)
	UMLAL2_ELEM(19, 9, 0, 3)
	UMLAL_ELEM(20, 10, 0, 3)
	UMLAL2_ELEM(21, 10, 0, 3)
	UMLAL_ELEM(22, 11, 0, 3)

	// Row 4: active [2..6]
	FLDPQ 256(R16), (F8, F9)
	FLDPQ 288(R16), (F10, F11)
	UMLAL_ELEM(18, 9, 1, 0)
	UMLAL2_ELEM(19, 9, 1, 0)
	UMLAL_ELEM(20, 10, 1, 0)
	UMLAL2_ELEM(21, 10, 1, 0)
	UMLAL_ELEM(22, 11, 1, 0)

	// Row 5: active [2..7] — initializes V23 via UMULL2_ELEM!
	FLDPQ 320(R16), (F8, F9)
	FLDPQ 352(R16), (F10, F11)
	UMLAL_ELEM(18, 9, 1, 1)
	UMLAL2_ELEM(19, 9, 1, 1)
	UMLAL_ELEM(20, 10, 1, 1)
	UMLAL2_ELEM(21, 10, 1, 1)
	UMLAL_ELEM(22, 11, 1, 1)
	UMULL2_ELEM(23, 11, 1, 1)

	// Row 6: active [2..7]
	FLDPQ 384(R16), (F8, F9)
	FLDPQ 416(R16), (F10, F11)
	UMLAL_ELEM(18, 9, 1, 2)
	UMLAL2_ELEM(19, 9, 1, 2)
	UMLAL_ELEM(20, 10, 1, 2)
	UMLAL2_ELEM(21, 10, 1, 2)
	UMLAL_ELEM(22, 11, 1, 2)
	UMLAL2_ELEM(23, 11, 1, 2)

	// Row 7: active [3..7]
	FLDPQ 448(R16), (F8, F9)
	FLDPQ 480(R16), (F10, F11)
	UMLAL2_ELEM(19, 9, 1, 3)
	UMLAL_ELEM(20, 10, 1, 3)
	UMLAL2_ELEM(21, 10, 1, 3)
	UMLAL_ELEM(22, 11, 1, 3)
	UMLAL2_ELEM(23, 11, 1, 3)

	// Row 8: active [3..7]
	FLDPQ 512(R16), (F8, F9)
	FLDPQ 544(R16), (F10, F11)
	UMLAL2_ELEM(19, 9, 2, 0)
	UMLAL_ELEM(20, 10, 2, 0)
	UMLAL2_ELEM(21, 10, 2, 0)
	UMLAL_ELEM(22, 11, 2, 0)
	UMLAL2_ELEM(23, 11, 2, 0)

	// Row 9: active [4..7]
	FLDPQ 608(R16), (F10, F11)
	UMLAL_ELEM(20, 10, 2, 1)
	UMLAL2_ELEM(21, 10, 2, 1)
	UMLAL_ELEM(22, 11, 2, 1)
	UMLAL2_ELEM(23, 11, 2, 1)

	// Row 10: active [4..7]
	FLDPQ 672(R16), (F10, F11)
	UMLAL_ELEM(20, 10, 2, 2)
	UMLAL2_ELEM(21, 10, 2, 2)
	UMLAL_ELEM(22, 11, 2, 2)
	UMLAL2_ELEM(23, 11, 2, 2)

	// Row 11: active [5..7]
	FLDPQ 736(R16), (F10, F11)
	UMLAL2_ELEM(21, 10, 2, 3)
	UMLAL_ELEM(22, 11, 2, 3)
	UMLAL2_ELEM(23, 11, 2, 3)

	// Row 12: active [5..7]
	FLDPQ 800(R16), (F10, F11)
	UMLAL2_ELEM(21, 10, 3, 0)
	UMLAL_ELEM(22, 11, 3, 0)
	UMLAL2_ELEM(23, 11, 3, 0)

	// Row 13: active [6..7]
	FLDPQ 864(R16), (F10, F11)
	UMLAL_ELEM(22, 11, 3, 1)
	UMLAL2_ELEM(23, 11, 3, 1)

	// Row 14: active [6..7]
	FLDPQ 928(R16), (F10, F11)
	UMLAL_ELEM(22, 11, 3, 2)
	UMLAL2_ELEM(23, 11, 3, 2)

	// Row 15: active [7]
	FLDPQ 992(R16), (F10, F11)
	UMLAL2_ELEM(23, 11, 3, 3)

	// Streaming base-2^32 carry chain across acc[15..0] -> big-endian 64-bit words in R8..R15.
	VMOV V23.D[0], R20
	VMOV V23.D[1], R21
	VMOV V22.D[0], R22
	VMOV V22.D[1], R23
	ADD  R19, R21, R21 // acc[15] += limb16*radixB + limb17

	ADD   R21>>32, R20, R20
	ADD   R20>>32, R23, R23
	ADD   R23>>32, R22, R22
	LSR   $32, R22, R24 // carry to acc[11]
	MOVWU R21, R21
	ORR   R20<<32, R21, R15 // words 14,15
	MOVWU R23, R23
	ORR   R22<<32, R23, R14 // words 12,13

	VMOV  V21.D[0], R20
	VMOV  V21.D[1], R21
	VMOV  V20.D[0], R22
	VMOV  V20.D[1], R23
	ADD   R24, R21, R21
	ADD   R21>>32, R20, R20
	ADD   R20>>32, R23, R23
	ADD   R23>>32, R22, R22
	LSR   $32, R22, R24 // carry to acc[7]
	MOVWU R21, R21
	ORR   R20<<32, R21, R13 // words 10,11
	MOVWU R23, R23
	ORR   R22<<32, R23, R12 // words 8,9

	VMOV  V19.D[0], R20
	VMOV  V19.D[1], R21
	VMOV  V18.D[0], R22
	VMOV  V18.D[1], R23
	ADD   R24, R21, R21
	ADD   R21>>32, R20, R20
	ADD   R20>>32, R23, R23
	ADD   R23>>32, R22, R22
	LSR   $32, R22, R24 // carry to acc[3]
	MOVWU R21, R21
	ORR   R20<<32, R21, R11 // words 6,7
	MOVWU R23, R23
	ORR   R22<<32, R23, R10 // words 4,5

	VMOV  V17.D[0], R20
	VMOV  V17.D[1], R21
	VMOV  V16.D[0], R22
	VMOV  V16.D[1], R23
	ADD   R24, R21, R21
	ADD   R21>>32, R20, R20
	ADD   R20>>32, R23, R23
	ADD   R23>>32, R22, R22
	LSR   $32, R22, R24
	CBNZ  R24, dec64_err_overflow
	MOVWU R21, R21
	ORR   R20<<32, R21, R9 // words 2,3
	MOVWU R23, R23
	ORR   R22<<32, R23, R8 // words 0,1

	// Count outZeros across R8..R15 (already big-endian in registers) and compare to R6 (zeros).
	CLZ  R8, R19
	CLZ  R9, R20
	CLZ  R10, R21
	CLZ  R11, R22
	CLZ  R12, R23
	CLZ  R13, R24
	CLZ  R14, R25
	CLZ  R15, R26
	ADD  $64, R26, R3
	CMP  $64, R25
	CSEL EQ, R3, R25, R25
	ADD  $64, R25, R3
	CMP  $64, R24
	CSEL EQ, R3, R24, R24
	ADD  $64, R24, R3
	CMP  $64, R23
	CSEL EQ, R3, R23, R23
	ADD  $64, R23, R3
	CMP  $64, R22
	CSEL EQ, R3, R22, R22
	ADD  $64, R22, R3
	CMP  $64, R21
	CSEL EQ, R3, R21, R21
	ADD  $64, R21, R3
	CMP  $64, R20
	CSEL EQ, R3, R20, R20
	ADD  $64, R20, R3
	CMP  $64, R19
	CSEL EQ, R3, R19, R19
	LSR  $3, R19, R19
	CMP  R6, R19
	BLO  dec64_err_overflow
	BHI  dec64_err_len

	REV  R8, R8
	REV  R9, R9
	REV  R10, R10
	REV  R11, R11
	REV  R12, R12
	REV  R13, R13
	REV  R14, R14
	REV  R15, R15
	STP  (R8, R9), (R0)
	STP  (R10, R11), 16(R0)
	STP  (R12, R13), 32(R0)
	STP  (R14, R15), 48(R0)
	MOVD ZR, ret+24(FP)
	RET

dec64_all_zeros:
	CMP  $64, R2
	BNE  dec64_err_len
	STP  (ZR, ZR), (R0)
	STP  (ZR, ZR), 16(R0)
	STP  (ZR, ZR), 32(R0)
	STP  (ZR, ZR), 48(R0)
	MOVD ZR, ret+24(FP)
	RET

dec64_err_len:
	MOVD $1, R0
	MOVD R0, ret+24(FP)
	RET

dec64_err_overflow:
	MOVD $2, R0
	MOVD R0, ret+24(FP)
	RET

dec64_err_char:
	MOVD $3, R0
	MOVD R0, ret+24(FP)
	RET
