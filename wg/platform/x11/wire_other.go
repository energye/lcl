//go:build !linux

// Package x11 是纯 Go X11 协议实现（仅 linux 构建可用）。
//
// 本文件是非 linux 构建的编译占位：包存在但不提供功能，任何使用都会
// 得到 ErrNoBackend。
package x11

import "github.com/energye/lcl/wg/platform"

// Conn 是占位连接类型（非 linux 不可用）。
type Conn struct{}

// Dial 在非 linux 返回 ErrNoBackend。
func Dial(string) (*Conn, error) { return nil, platform.ErrNoBackend }

// Close 占位。
func (*Conn) Close() error { return nil }
