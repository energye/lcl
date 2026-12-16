//go:build !linux

// Package freetype 是 purego FreeType 字形后端（仅 linux 构建可用）。
// 本文件是非 linux 编译占位。
package freetype

import "github.com/energye/lcl/wg/platform"

// New 在非 linux 返回 ErrNoBackend。
func New() (platform.GlyphMaskBackend, error) { return nil, platform.ErrNoBackend }
