//go:build linux

package freetype

import "unsafe"

// unsafePointer 是 unsafe.Pointer 的别名（结构体指针转换用）。
type unsafePointer = unsafe.Pointer

// unsafePointerFrom 把 uintptr 转回指针（vet 安全的双跳惯例）。
func unsafePointerFrom(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

// unsafeSlice 把 (ptr,len) 转为 []byte 视图（掩版像素读取）。
func unsafeSlice(p uintptr, n int) []byte {
	if p == 0 || n <= 0 {
		return nil
	}
	return unsafe.Slice((*byte)(unsafePointerFrom(p)), n)
}
