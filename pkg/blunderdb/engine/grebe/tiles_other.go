// SPDX-License-Identifier: MIT

//go:build !amd64 || purego

package grebe

func tiled() bool { return false }

func tileKernel(*float32, uintptr, *float32, *int32, int, *float32, *float32, uintptr, float32) {
	panic("grebe: no tiled kernel in this build")
}
