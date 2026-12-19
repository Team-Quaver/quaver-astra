//go:build !(linux && !android && (amd64 || arm64 || loong64))

package glass

// The SPIR-V modules compiled ahead of time are for the Vulkan renderer,
// on Linux alone.
var spirvModule, blurSPIRVModule []byte

const spirvSum, blurSPIRVSum = "", ""
