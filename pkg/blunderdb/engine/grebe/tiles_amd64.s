// SPDX-License-Identifier: MIT

//go:build amd64 && !purego

#include "textflag.h"

// Y0 to Y7 hold the sums, two registers a row; Y8 and Y9 the weights of one
// input. Multiply and add stay apart: a fused one gives other bits.

#define ROW(x, lo, hi) \
	VBROADCASTSS (x)(AX*4), Y10 \
	VMULPS       Y8, Y10, Y11   \
	VADDPS       Y11, lo, lo    \
	VMULPS       Y9, Y10, Y12   \
	VADDPS       Y12, hi, hi

#define STORE(out, lo, hi) \
	VMAXPS  Y13, lo, lo \
	VMOVUPS lo, (out)   \
	VMAXPS  Y13, hi, hi \
	VMOVUPS hi, 32(out)

// func tileKernel(x *float32, xStride uintptr, weight *float32, live *int32, n int, bias, out *float32, outStride uintptr, floor float32)
TEXT ·tileKernel(SB), NOSPLIT, $0-68
	MOVQ x+0(FP), SI
	MOVQ xStride+8(FP), R11
	MOVQ weight+16(FP), DX
	MOVQ live+24(FP), DI
	MOVQ n+32(FP), CX
	MOVQ bias+40(FP), BX

	LEAQ (SI)(R11*4), R8
	LEAQ (R8)(R11*4), R9
	LEAQ (R9)(R11*4), R10

	VMOVUPS (BX), Y0
	VMOVUPS 32(BX), Y1
	VMOVAPS Y0, Y2
	VMOVAPS Y1, Y3
	VMOVAPS Y0, Y4
	VMOVAPS Y1, Y5
	VMOVAPS Y0, Y6
	VMOVAPS Y1, Y7

	LEAQ (DI)(CX*4), CX

input:
	MOVLQSX (DI), AX
	MOVQ    AX, BX
	SHLQ    $6, BX
	VMOVUPS (DX)(BX*1), Y8
	VMOVUPS 32(DX)(BX*1), Y9
	ROW(SI, Y0, Y1)
	ROW(R8, Y2, Y3)
	ROW(R9, Y4, Y5)
	ROW(R10, Y6, Y7)
	ADDQ    $4, DI
	CMPQ    DI, CX
	JB      input

	MOVQ out+48(FP), DI
	MOVQ outStride+56(FP), R11
	VBROADCASTSS floor+64(FP), Y13
	STORE(DI, Y0, Y1)
	LEAQ (DI)(R11*4), DI
	STORE(DI, Y2, Y3)
	LEAQ (DI)(R11*4), DI
	STORE(DI, Y4, Y5)
	LEAQ (DI)(R11*4), DI
	STORE(DI, Y6, Y7)
	VZEROUPPER
	RET
