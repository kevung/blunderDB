// SPDX-License-Identifier: MIT

//go:build amd64 && !purego

package grebe

import "github.com/kevung/blunderdb/pkg/blunderdb/engine/gammonnet"

// tiled reports whether the kernel below runs here. It follows gammonnet's own
// choice, so that gammonnet.KernelEnv pins both.
func tiled() bool { return gammonnet.KernelName() == "avx2" }

// tileKernel computes 16 units over 4 positions. The rows of x and out are
// xStride and outStride float32 apart; live lists the n inputs to sum, n at
// least 1, ascending.
//
//go:noescape
func tileKernel(x *float32, xStride uintptr, weight *float32, live *int32, n int, bias, out *float32, outStride uintptr, floor float32)
