package widgets

import (
	"fmt"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/theme"
)

// T9 性能/压力矩阵：逐键延迟 p50/p95/p99 与文档规模无关性、10k/50k/1M 行
// 挂载/深跳/编辑/全选/撤销、1MB 粘贴/连续回车/IME 快速提交、滚轮风暴、
// 重建/主题/resize 风暴、内存与行池有界、空闲不额外请求帧。
// 阈值取"宽松回归线"（与 §6A 探针 16ms 同量级），只防数量级退化，不锁机器。

func taPercentile(ds []time.Duration, p int) time.Duration {
	if len(ds) == 0 {
		return 0
	}
	cp := append([]time.Duration(nil), ds...)
	sort.Slice(cp, func(i, j int) bool { return cp[i] < cp[j] })
	idx := (len(cp)*p+99)/100 - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

// taKeyLatency 返回中段逐键延迟样本（预热 10 键后测 n 键）。
func taKeyLatency(t *testing.T, doc string, n int) []time.Duration {
	t.Helper()
	r, ta := mountAt(t, doc, 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	e.SetSelection(input.RangeAt(e.LineStart(e.LineCount() / 2)))
	for i := 0; i < 10; i++ {
		taType(r, "w", 0)
	}
	// 测量前把初始化垃圾收掉：50k 文档构建触发的 GC 若落在测量窗口，
	// 单个 40ms+ 的 STW 会把 p99 打穿（门禁高负载下实测偶发）。
	runtime.GC()
	ds := make([]time.Duration, 0, n)
	for i := 0; i < n; i++ {
		t0 := time.Now()
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "z"})
		ds = append(ds, time.Since(t0))
	}
	return ds
}

// TestTextAreaPerfKeyLatency 逐键延迟 p50/p95/p99；1k 行 vs 50k 行不出现
// O(文档) 退化。
func TestTextAreaPerfKeyLatency(t *testing.T) {
	small := taKeyLatency(t, manyLines(1000), 120)
	// 50k 用 600 键：p99 允许 <1%（6 个样本）的调度/GC 抖动，
	// 但真实的数量级退化会让整体分布抬高，仍会失败。
	large := taKeyLatency(t, manyLines(50000), 600)
	report := func(name string, ds []time.Duration) (p50, p95, p99 time.Duration) {
		p50, p95, p99 = taPercentile(ds, 50), taPercentile(ds, 95), taPercentile(ds, 99)
		t.Logf("%s: p50=%v p95=%v p99=%v", name, p50, p95, p99)
		return
	}
	_, p95Small, _ := report("1k 行", small)
	_, p95Large, p99Large := report("50k 行", large)
	// 回归线：与 §6A 探针同量级（16ms）；p99 放宽一倍。
	if p95Large > 16*time.Millisecond {
		t.Fatalf("50k 行逐键 P95=%v，阈值 16ms", p95Large)
	}
	if p99Large > 32*time.Millisecond {
		t.Fatalf("50k 行逐键 P99=%v，阈值 32ms", p99Large)
	}
	// 不随文档规模退化：50k 行 P95 ≤ 1k 行 P95×4 + 3ms（基线含噪声）。
	if p95Large > p95Small*4+3*time.Millisecond {
		t.Fatalf("逐键延迟随文档规模退化: 1k=%v 50k=%v", p95Small, p95Large)
	}
}

// TestTextAreaPerfHugeDocs 10k/50k/1M 行：挂载、Ctrl+End 深跳、深位键入、
// 全选删除、单步撤销的量级预算与行池上限。
func TestTextAreaPerfHugeDocs(t *testing.T) {
	cases := []struct {
		lines int
		mount time.Duration
		jump  time.Duration
		edit  time.Duration
		clear time.Duration
		undo  time.Duration
	}{
		{10000, 300 * time.Millisecond, 100 * time.Millisecond, 100 * time.Millisecond, 500 * time.Millisecond, 500 * time.Millisecond},
		{50000, 800 * time.Millisecond, 150 * time.Millisecond, 150 * time.Millisecond, 1500 * time.Millisecond, 1500 * time.Millisecond},
		{1000000, 5 * time.Second, 400 * time.Millisecond, 400 * time.Millisecond, 5 * time.Second, 5 * time.Second},
	}
	for _, c := range cases {
		t.Run(strconv.Itoa(c.lines)+"行", func(t *testing.T) {
			doc := manyLines(c.lines) // 文档构造不计入预算
			begin := time.Now()
			r, ta := mountAt(t, doc, 360, 140)
			mountCost := time.Since(begin)
			if mountCost > c.mount {
				t.Fatalf("挂载 %v，预算 %v", mountCost, c.mount)
			}
			e := ta.Editor()
			focusTA(r, ta)
			// 深跳：Ctrl+End。
			begin = time.Now()
			taKey(r, input.CodeEnd, input.ModControl)
			jumpCost := time.Since(begin)
			if jumpCost > c.jump {
				t.Fatalf("Ctrl+End 深跳 %v，预算 %v", jumpCost, c.jump)
			}
			if e.FocusPosition() != e.Len() {
				t.Fatalf("深跳未到文末")
			}
			// 深位键入 20 字。
			begin = time.Now()
			for i := 0; i < 20; i++ {
				taType(r, "x", 0)
			}
			editCost := time.Since(begin)
			if editCost > c.edit {
				t.Fatalf("深位键入 20 字 %v，预算 %v", editCost, c.edit)
			}
			// 全选删除 + 单步撤销。
			begin = time.Now()
			taKey(r, input.CodeA, input.ModControl)
			taKey(r, input.CodeDelete, 0)
			clearCost := time.Since(begin)
			if clearCost > c.clear {
				t.Fatalf("全选删除 %v，预算 %v", clearCost, c.clear)
			}
			if e.LineCount() != 1 {
				t.Fatalf("全选删除后行数 %d", e.LineCount())
			}
			begin = time.Now()
			taKey(r, input.CodeZ, input.ModControl)
			undoCost := time.Since(begin)
			if undoCost > c.undo {
				t.Fatalf("撤销全选删除 %v，预算 %v", undoCost, c.undo)
			}
			if e.LineCount() != int32(c.lines)+1 {
				t.Fatalf("撤销后行数 %d，期望 %d", e.LineCount(), c.lines+1)
			}
			if n := ta.CachedLines(); n > 700 {
				t.Fatalf("行池失控: %d", n)
			}
			t.Logf("%d 行: mount=%v jump=%v edit20=%v clear=%v undo=%v cached=%d",
				c.lines, mountCost, jumpCost, editCost, clearCost, undoCost, ta.CachedLines())
		})
	}
}

// TestTextAreaPerfPasteEnterIME 1MB/2 万行粘贴、连续回车、IME 快速提交的
// 量级预算与行池上限。
func TestTextAreaPerfPasteEnterIME(t *testing.T) {
	r, ta := mountTA(t, "")
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	var sb strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&sb, "第 %05d 行 大段粘贴内容abcdefghij;\n", i+1)
	}
	e.Clipboard.WriteText(sb.String()) // ≈1MB
	focusTA(r, ta)
	begin := time.Now()
	taClipKeys(r, input.CodeV, input.ModControl)
	if d := time.Since(begin); d > 500*time.Millisecond {
		t.Fatalf("1MB/2 万行粘贴 %v，预算 500ms", d)
	}
	if e.LineCount() != 20001 || ta.CachedLines() > 700 {
		t.Fatalf("粘贴后 lines=%d cached=%d", e.LineCount(), ta.CachedLines())
	}
	t.Logf("1MB 粘贴: %v", time.Since(begin))

	// 连续回车 300 次。
	begin = time.Now()
	for i := 0; i < 300; i++ {
		taType(r, "\r", 0)
	}
	if d := time.Since(begin); d > 500*time.Millisecond {
		t.Fatalf("连续回车 300 次 %v，预算 500ms", d)
	}
	t.Logf("连续回车 300 次: %v", time.Since(begin))

	// IME 快速组合/提交 120 轮（组合暂超 + 提交截断路径）。
	before := e.Len()
	begin = time.Now()
	for i := 0; i < 120; i++ {
		e.SetComposingRegion(e.FocusPosition(), e.FocusPosition(), "nihao")
		e.CommitComposingWith("你")
	}
	if d := time.Since(begin); d > 500*time.Millisecond {
		t.Fatalf("IME 组合提交 120 轮 %v，预算 500ms", d)
	}
	if e.Len() != before+120 {
		t.Fatalf("IME 快速提交结果 len=%d，期望 %d", e.Len(), before+120)
	}
	t.Logf("IME 提交 120 轮: %v", time.Since(begin))
	// 单步撤销（最近一次组合提交）。
	e.Undo()
	if e.Len() != before+119 {
		t.Fatalf("撤销一次后 len=%d，期望 %d", e.Len(), before+119)
	}
}

// TestTextAreaPerfScrollStorm 滚轮突发 2000 次 + 拖选移动 300 次：量级预算、
// 偏移 clamp、插入符不动。
func TestTextAreaPerfScrollStorm(t *testing.T) {
	r, ta := mountAt(t, manyLines(2000), 360, 140)
	e := ta.Editor()
	focusTA(r, ta)
	caret := e.FocusPosition()
	begin := time.Now()
	for i := 0; i < 2000; i++ {
		dir := float32(1)
		if i%3 == 2 {
			dir = -1
		}
		taWheel(r, 0, dir*60, 0)
	}
	if d := time.Since(begin); d > time.Second {
		t.Fatalf("滚轮突发 2000 次 %v，预算 1s", d)
	}
	if e.FocusPosition() != caret {
		t.Fatal("滚轮风暴移动了插入符")
	}
	if ta.scrollPx < 0 || ta.scrollPx > maxScrollPx(ta)+0.5 {
		t.Fatalf("滚轮风暴后偏移越界: %v/%v", ta.scrollPx, maxScrollPx(ta))
	}
	if n := ta.CachedLines(); n > 700 {
		t.Fatalf("滚轮风暴后行池失控: %d", n)
	}
	// 拖选移动 300 次（同一行内往返）。
	e.SetSelection(input.RangeAt(0))
	begin = time.Now()
	taDown(r, geom.Pt(ta.padX+2, taLineY(ta, 0)), 1, 0)
	for i := 0; i < 300; i++ {
		x := ta.padX + float32(10+int(float32(i%100)))
		taMove(r, geom.Pt(x, taLineY(ta, 0)))
	}
	taUp(r, geom.Pt(ta.padX+50, taLineY(ta, 0)))
	if d := time.Since(begin); d > 500*time.Millisecond {
		t.Fatalf("拖选移动 300 次 %v，预算 500ms", d)
	}
	t.Logf("滚轮 2000 + 拖选 300: %v", time.Since(begin))
}

// TestTextAreaPerfRebuildThemeResize 重建/主题/resize 风暴：30 轮交替
// 主题与尺寸重建，文本保留、行池有界、耗时量级预算。
func TestTextAreaPerfRebuildThemeResize(t *testing.T) {
	r, ta := mountTA(t, manyLines(10000))
	e := ta.Editor()
	focusTA(r, ta)
	want := e.Value().Text
	begin := time.Now()
	for i := 0; i < 30; i++ {
		if i%2 == 0 {
			r.ctx.Theme = theme.Dark()
		} else {
			r.ctx.Theme = theme.Default()
		}
		ta.Width = 360
		if i%3 == 0 {
			ta.Height = 120
		} else {
			ta.Height = 160
		}
		taRebuild(r, ta)
	}
	if d := time.Since(begin); d > 3*time.Second {
		t.Fatalf("30 轮重建风暴 %v，预算 3s", d)
	}
	if got := ta.Editor().Value().Text; got != want {
		t.Fatal("重建风暴丢失文本")
	}
	if n := ta.CachedLines(); n > 700 {
		t.Fatalf("重建风暴后行池失控: %d", n)
	}
	t.Logf("重建/主题/resize 30 轮: %v", time.Since(begin))
}

// TestTextAreaPerfMemoryBounded 挂载/卸载 10 轮与 200 次撤销/重做：行池与
// 撤销栈有界、堆增长在宽松预算内。
func TestTextAreaPerfMemoryBounded(t *testing.T) {
	doc := manyLines(10000)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for round := 0; round < 10; round++ {
		r, ta := mountTA(t, doc)
		focusTA(r, ta)
		taKey(r, input.CodeEnd, input.ModControl)
		for i := 0; i < 5; i++ {
			taType(r, "x", 0)
		}
		if n := ta.CachedLines(); n > 700 {
			t.Fatalf("第 %d 轮行池失控: %d", round, n)
		}
		r.root.Remove(ta.rootNode) // 卸载
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	growth := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("10 轮挂载/卸载后堆增长: %.1fMB（live=%dKB）", float64(growth)/(1<<20), after.HeapAlloc>>10)
	if growth > 64<<20 {
		t.Fatalf("挂载/卸载 10 轮堆增长 %.1fMB，预算 64MB", float64(growth)/(1<<20))
	}

	// 撤销栈深度上限（64）：70 次编辑只保留 64 条。
	r, ta := mountTA(t, "")
	e := ta.Editor()
	focusTA(r, ta)
	for i := 0; i < 70; i++ {
		e.InsertText("a")
	}
	n := 0
	for e.Undo() {
		n++
	}
	if n != 64 {
		t.Fatalf("撤销深度 %d，期望 64", n)
	}
	m := 0
	for e.Redo() {
		m++
	}
	if m != 64 {
		t.Fatalf("重做深度 %d，期望 64", m)
	}
}

// TestTextAreaPerfIdleNoFrame 稳态绘制不再请求帧（空闲不整页重绘；caret
// 闪烁由宿主 530ms 相位驱动，见 container.go）。
func TestTextAreaPerfIdleNoFrame(t *testing.T) {
	r := newControlRig()
	frames := 0
	r.ctx.RequestFrame = func() { frames++ }
	ta := NewTextArea("")
	ta.Value = manyLines(50)
	ta.Width, ta.Height = 360, 140
	r.mount(ta)
	base := frames
	if base < 1 {
		t.Fatalf("Build/首绘应至少请求一次帧: %d", base)
	}
	// 稳态：反复走非编辑绘制路径（滚动条 on-change / 行重绘）不应再请求帧。
	for i := 0; i < 100; i++ {
		ta.paintLines(false)
	}
	if frames != base {
		t.Fatalf("稳态绘制请求了 %d 次帧（空闲不应整页重绘）", frames-base)
	}
	// 编辑仍需要帧。
	focusTA(r, ta)
	taType(r, "x", 0)
	if frames <= base {
		t.Fatal("编辑应请求帧")
	}
}

// BenchmarkTextAreaTyping10k 万行文档中段逐键：ns/op + 分配。
func BenchmarkTextAreaTyping10k(b *testing.B) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 160
	ta.Value = manyLines(10000)
	r.mount(ta)
	e := ta.Editor()
	focusTA(r, ta)
	e.SetSelection(input.RangeAt(e.LineStart(5000)))
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		r.disp.Key(&input.KeyEvent{Kind: input.KeyDown, Text: "a"})
	}
}

// BenchmarkTextAreaWheel10k 万行文档稳态滚轮：ns/op + 分配。
func BenchmarkTextAreaWheel10k(b *testing.B) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 160
	ta.Value = manyLines(10000)
	r.mount(ta)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		dir := float32(1)
		if i%2 == 1 {
			dir = -1
		}
		r.disp.Wheel(&input.WheelEvent{Delta: geom.Pt(0, dir*60), Pos: geom.Pt(20, 20)})
	}
}

// BenchmarkTextAreaDeepJump50k 5 万行随机深跳（选区驱动滚动）：ns/op。
func BenchmarkTextAreaDeepJump50k(b *testing.B) {
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 160
	ta.Value = manyLines(50000)
	r.mount(ta)
	e := ta.Editor()
	focusTA(r, ta)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		e.SetSelection(input.RangeAt(e.LineStart(int32(i*7919) % e.LineCount())))
	}
}

// BenchmarkTextAreaPaste20k 2 万行粘贴+撤销的完整往返：ns/op。
func BenchmarkTextAreaPaste20k(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&sb, "第 %05d 行 大段粘贴内容abcdefghij;\n", i+1)
	}
	text := sb.String()
	r := newControlRig()
	ta := NewTextArea("")
	ta.Width, ta.Height = 360, 160
	r.mount(ta)
	e := ta.Editor()
	e.Clipboard = input.NewMemoryClipboard()
	e.Clipboard.WriteText(text)
	focusTA(r, ta)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		taClipKeys(r, input.CodeV, input.ModControl)
		e.Undo()
	}
}
