//go:build !amd64 && !arm64

package ccall

// The argument placement here knows the amd64 and arm64 C ABIs and no others,
// so any other architecture fails to build, naming the reason.
const intRegs = ccall_supports_only_amd64_and_arm64
