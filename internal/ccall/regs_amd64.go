//go:build !windows

package ccall

// intRegs is how many integer arguments go in registers: rdi, rsi, rdx, rcx, r8
// and r9.
const intRegs = 6
