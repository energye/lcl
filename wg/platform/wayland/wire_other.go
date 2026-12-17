//go:build !linux

// Package wayland 是纯 Go Wayland 客户端协议栈（仅 linux 构建可用）。
//
// 本文件是非 linux 构建的编译占位：包存在但不提供功能。
package wayland

import "github.com/energye/lcl/wg/platform"

// Conn 是占位连接类型（非 linux 不可用）。
type Conn struct{}

// Dial 在非 linux 返回 ErrNoBackend。
func Dial() (*Conn, error) { return nil, platform.ErrNoBackend }

// Close 占位。
func (*Conn) Close() error { return nil }
