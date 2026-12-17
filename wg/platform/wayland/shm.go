//go:build linux

package wayland

import (
	"fmt"
	"os"
	"syscall"
)

// ShmSegment 是一块 wl_shm 共享内存 + 双缓冲 wl_buffer。
//
// 客户端把整窗 XRGB 像素写进 mmap，双缓冲交替 attach/commit；
// 合成器通过 wl_buffer.release 归还缓冲（T2 Presenter 闭环用）。
// 后端用 /dev/shm 匿名临时文件（立即 unlink，fd 持有即存活）——纯
// syscall 包没有 memfd_create，且该法架构无关。
type ShmSegment struct {
	Pool   *ShmPool
	FD     int
	Buf    []byte // mmap 视图（stride = w*4）
	W, H   int
	Stride int

	Buffers [2]*Buffer
	owner   *Shm
	file    *os.File
}

// NewSegment 创建 w×h 的双缓冲共享段（XRGB8888）。
func (sh *Shm) NewSegment(w, h int) (*ShmSegment, error) {
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("wayland: 段尺寸非法 %dx%d", w, h)
	}
	stride := w * 4
	size := stride * h * 2 // 两块缓冲共用一段
	dir := "/dev/shm"
	if _, err := os.Stat(dir); err != nil {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, "wg-shm-*")
	if err != nil {
		return nil, fmt.Errorf("wayland: 创建共享内存: %v", err)
	}
	name := f.Name()
	fd := int(f.Fd())
	_ = os.Remove(name) // 匿名化：fd 持有即存活
	if err := syscall.Ftruncate(fd, int64(size)); err != nil {
		f.Close()
		return nil, fmt.Errorf("wayland: ftruncate: %v", err)
	}
	buf, err := syscall.Mmap(fd, 0, size, syscall.PROT_READ|syscall.PROT_WRITE, syscall.MAP_SHARED)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("wayland: mmap: %v", err)
	}
	pool := sh.CreatePool(fd, int32(size))
	seg := &ShmSegment{Pool: pool, FD: fd, Buf: buf, W: w, H: h, Stride: stride, owner: sh, file: f}
	for i := 0; i < 2; i++ {
		seg.Buffers[i] = pool.CreateBuffer(int32(i*stride*h), int32(w), int32(h), int32(stride), FormatXRGB8888)
	}
	return seg, nil
}

// Frame 返回第 i 块缓冲的 mmap 视图。
func (s *ShmSegment) Frame(i int) []byte {
	off := i * s.Stride * s.H
	return s.Buf[off : off+s.Stride*s.H]
}

// Close 释放映射与 fd（wl 对象随连接销毁）。
func (s *ShmSegment) Close() {
	if s.Buf != nil {
		syscall.Munmap(s.Buf)
		s.Buf = nil
	}
	if s.file != nil {
		s.file.Close()
		s.file = nil
		s.FD = -1
	}
}

// shmTempFD 创建匿名共享内存临时文件并返回 fd（调用方负责 Close）。
func shmTempFD(size int) (int, error) {
	dir := "/dev/shm"
	if _, err := os.Stat(dir); err != nil {
		dir = os.TempDir()
	}
	f, err := os.CreateTemp(dir, "wg-shmfd-*")
	if err != nil {
		return -1, err
	}
	name := f.Name()
	fd := int(f.Fd())
	_ = os.Remove(name)
	if err := syscall.Ftruncate(fd, int64(size)); err != nil {
		f.Close()
		return -1, err
	}
	// 调用方需要 fd 在 Send 期间有效：这里返回 dup 后的 fd，file 关闭不影
	// 响它（fd 副本独立）。
	dup, err := syscall.Dup(fd)
	f.Close()
	if err != nil {
		return -1, err
	}
	return dup, nil
}
