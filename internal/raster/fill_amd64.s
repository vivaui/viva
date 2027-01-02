#include "textflag.h"

// Fill tightly packed device pixels using SSE2 stores. The caller supplies
// whole pixels, and a final scalar loop handles the last incomplete vector.
TEXT ·fillPixels32(SB), NOSPLIT, $0-28
	MOVQ pixels_base+0(FP), DI
	MOVQ pixels_len+8(FP), CX
	MOVL pixel+24(FP), AX
	MOVD AX, X0
	PSHUFL $0, X0, X0

loop64:
	CMPQ CX, $64
	JB loop16
	MOVOU X0, 0(DI)
	MOVOU X0, 16(DI)
	MOVOU X0, 32(DI)
	MOVOU X0, 48(DI)
	ADDQ $64, DI
	SUBQ $64, CX
	JMP loop64

loop16:
	CMPQ CX, $16
	JB tail
	MOVOU X0, 0(DI)
	ADDQ $16, DI
	SUBQ $16, CX
	JMP loop16

tail:
	TESTQ CX, CX
	JZ done
	MOVL AX, 0(DI)
	ADDQ $4, DI
	SUBQ $4, CX
	JMP tail

done:
	RET
