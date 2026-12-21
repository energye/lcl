//go:build linux

package x11

// X11 呈现层契约（resize 黑块回归）：
// SHM 段容量必须可查询，Presenter 才能在窗口放大时判断是否需要重建
// （段固化在启动尺寸→upload 容量检查拦下整帧→屏幕黑块，实测根因）。

import "testing"

func TestShmSegmentSize(t *testing.T) {
	var nilSeg *ShmSegment
	if got := nilSeg.Size(); got != 0 {
		t.Fatalf("nil 段 Size=%d，期望 0", got)
	}
	seg := &ShmSegment{size: 42}
	if got := seg.Size(); got != 42 {
		t.Fatalf("Size=%d，期望 42", got)
	}
}

// TestDrawableDiffGuards 读回校验的输入护栏：空帧/非法尺寸必须返回
// ok=false 而不是误判 diff=0（双缓冲上屏以此决定是否可 ack）。
func TestDrawableDiffGuards(t *testing.T) {
	p := &Presenter{}
	if _, ok := p.drawableDiff(0, nil, 10, 10); ok {
		t.Fatalf("nil staged 不应通过校验")
	}
	if _, ok := p.drawableDiff(0, make([]byte, 100), 10, 0); ok {
		t.Fatalf("h=0 不应通过校验")
	}
	if _, ok := p.drawableDiff(0, make([]byte, 9), 10, 10); ok {
		t.Fatalf("staged 不足一帧不应通过校验")
	}
}
