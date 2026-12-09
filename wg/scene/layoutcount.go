package scene

import (
	"fmt"
	"strings"
	"sync/atomic"
)

// 布局计数诊断（D6）：验证布局协议的计算复杂度。
//
// 关闭时热路径只多一次原子读；开启后统计每次 Layout 的计算/缓存命中与
// 节点类型分布。诊断入口：wg-diag --layout-count；示例进程设
// WG_LAYOUT_COUNT=1 时 --selfcheck 会把首帧计数打到 stderr。
//
// 指标口径：单帧 computes ≤ 2×节点数 是单遍协议的验收线（旧两阶段协议
// 在嵌套 fillWidth/flex 权重链下呈指数级）。

// LayoutStats 是一次布局计数快照。
type LayoutStats struct {
	// Computes 是实际布局计算次数（约束缓存未命中）。
	Computes uint64
	// CacheHits 是约束缓存命中次数（未重排）。
	CacheHits uint64
	// ByKind 是计算次数按节点类型的分布。
	ByKind [KindCount]uint64
}

// String 返回可读摘要（byKind 只列非零项）。
func (s LayoutStats) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "computes=%d cacheHits=%d", s.Computes, s.CacheHits)
	first := true
	for k := 0; k < KindCount; k++ {
		if s.ByKind[k] == 0 {
			continue
		}
		if first {
			b.WriteString(" byKind: ")
			first = false
		} else {
			b.WriteString(" ")
		}
		fmt.Fprintf(&b, "%s=%d", Kind(k), s.ByKind[k])
	}
	return b.String()
}

// Ratio 返回 computes/节点数（协议复杂度指标）。
func (s LayoutStats) Ratio(nodes int) float64 {
	if nodes <= 0 {
		return 0
	}
	return float64(s.Computes) / float64(nodes)
}

var (
	layoutCountOn   atomic.Bool
	layoutComputes  atomic.Uint64
	layoutCacheHits atomic.Uint64
	layoutByKind    [KindCount]atomic.Uint64
)

// SetLayoutCountEnabled 开关布局计数（默认关闭）。
func SetLayoutCountEnabled(on bool) { layoutCountOn.Store(on) }

// LayoutCountEnabled 报告计数是否开启。
func LayoutCountEnabled() bool { return layoutCountOn.Load() }

// ResetLayoutStats 清零计数。
func ResetLayoutStats() {
	layoutComputes.Store(0)
	layoutCacheHits.Store(0)
	for i := range layoutByKind {
		layoutByKind[i].Store(0)
	}
}

// LayoutStatsSnapshot 返回当前计数快照。
func LayoutStatsSnapshot() LayoutStats {
	s := LayoutStats{
		Computes:  layoutComputes.Load(),
		CacheHits: layoutCacheHits.Load(),
	}
	for i := range layoutByKind {
		s.ByKind[i] = layoutByKind[i].Load()
	}
	return s
}
