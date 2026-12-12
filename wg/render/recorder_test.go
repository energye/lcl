package render

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
)

// replayFillClips 按光栅后端的语义回放指令表：Save/Restore 维护裁剪栈，
// ClipRect 与当前裁剪求交，返回每条 FillRect 生效的裁剪矩形。
func replayFillClips(dl *DisplayList, base geom.Rect) (clips []geom.Rect, endDepth int) {
	var stack []geom.Rect
	cur := base
	for _, c := range dl.Commands() {
		switch c.Op {
		case OpSave:
			stack = append(stack, cur)
		case OpRestore:
			if n := len(stack); n > 0 {
				cur = stack[n-1]
				stack = stack[:n-1]
			}
		case OpClipRect:
			cur = cur.Intersect(c.Rect)
		case OpFillRect:
			clips = append(clips, cur)
		}
	}
	return clips, len(stack)
}

func zzFill(r *Recorder, x, y, w, h float32) {
	r.FillRect(geom.RectXYWH(x, y, w, h), Fill(geom.RGBA(1, 2, 3)))
}

// TestRestartRebuildsScissorStack 分叉表必须自含裁剪栈：分叉发生在
// Save 作用域内时，新表头补写合成 Save+Clip，表内真实的 Restore 才能
// 落回父级裁剪；否则旧裁剪一直生效，把兄弟内容（滚动条一类覆盖层）裁掉。
func TestRestartRebuildsScissorStack(t *testing.T) {
	full := geom.RectXYWH(0, 0, 400, 300)
	scoped := geom.RectXYWH(0, 0, 100, 100)

	r := NewRecorder(nil)
	r.Save()
	r.ClipRect(scoped)
	zzFill(r, 10, 10, 20, 20) // 表 1：裁剪内
	l1, ok := r.Restart()
	if !ok {
		t.Fatal("首个分叉失败")
	}
	zzFill(r, 10, 10, 20, 20) // 表 2：仍在作用域内
	r.Restore()               // 真实 Restore：对应的 Save 在表 1
	zzFill(r, 200, 200, 20, 20)
	l2, ok := r.Restart()
	if !ok {
		t.Fatal("第二次分叉失败")
	}

	// 表 1 自含收尾（分叉时补齐打开的 Save）。
	if clips, depth := replayFillClips(l1, full); depth != 0 || len(clips) != 1 || clips[0] != scoped {
		t.Fatalf("表1 回放异常 depth=%d clips=%v", depth, clips)
	}
	// 表 2：作用域内绘制仍被裁剪；Restore 之后兄弟绘制**不得**再被裁剪。
	clips, depth := replayFillClips(l2, full)
	if depth != 0 {
		t.Fatalf("表2 Save/Restore 未平衡，残余深度 %d", depth)
	}
	if len(clips) != 2 {
		t.Fatalf("表2 绘制数 = %d，want 2", len(clips))
	}
	if clips[0] != scoped {
		t.Fatalf("表2 作用域内裁剪 = %v，want %v", clips[0], scoped)
	}
	if clips[1] != full {
		t.Fatalf("表2 兄弟内容被旧裁剪污染：%v，want %v", clips[1], full)
	}
}

// TestRestartNestedScopesNested 两级嵌套裁剪跨多次分叉：每级 Restore
// 都要回到对应父级裁剪，最终回到无裁剪。
func TestRestartNestedScopesNested(t *testing.T) {
	full := geom.RectXYWH(0, 0, 400, 300)
	a := geom.RectXYWH(0, 0, 200, 200)
	b := geom.RectXYWH(50, 50, 100, 100)

	r := NewRecorder(nil)
	r.Save()
	r.ClipRect(a)
	r.Save()
	r.ClipRect(b)
	l1, _ := r.Restart()
	zzFill(r, 60, 60, 10, 10) // b 内
	r.Restore()               // 回 a
	l2, _ := r.Restart()
	zzFill(r, 150, 150, 10, 10) // a 内、b 外
	r.Restore()                 // 回 full
	l3, _ := r.Restart()
	zzFill(r, 300, 250, 10, 10) // 无裁剪
	l4, _ := r.Restart()

	if _, depth := replayFillClips(l1, full); depth != 0 {
		t.Fatalf("表1 未自含平衡，残余深度 %d", depth)
	}
	c2, d2 := replayFillClips(l2, full)
	if d2 != 0 || len(c2) != 1 || c2[0] != b {
		t.Fatalf("表2 回放异常 depth=%d clips=%v", d2, c2)
	}
	c3, d3 := replayFillClips(l3, full)
	if d3 != 0 || len(c3) != 1 || c3[0] != a {
		t.Fatalf("表3 回放异常 depth=%d clips=%v", d3, c3)
	}
	c4, d4 := replayFillClips(l4, full)
	if d4 != 0 || len(c4) != 1 || c4[0] != full {
		t.Fatalf("表4 回放异常 depth=%d clips=%v", d4, c4)
	}
}

// 水平/垂直单笔画的路径包围盒是零高/零宽退化矩形：平移后必须照常进入
// 指令表。曾因 MapRect 把退化矩形折叠成原点空矩形，描边设备矩形落在
// 原点、被视口裁剪误丢（Collapse 自定义 "−" 图标滚动后消失）。
func TestStrokeDegenerateBoundsKeepsTranslation(t *testing.T) {
	clip := geom.RectXYWH(0, 0, 400, 300)
	r := NewRecorderAt(NewDisplayList(8), geom.Translate(88, 120), clip, true)
	h := NewPath()
	h.MoveTo(3, 7)
	h.LineTo(11, 7)
	r.StrokePath(h, Stroke(geom.RGBA(0, 0, 0), 1.2))
	off := NewPath()
	off.MoveTo(3, 700)
	off.LineTo(11, 700)
	r.StrokePath(off, Stroke(geom.RGBA(0, 0, 0), 1.2))
	cmds := r.Finish().Commands()
	if len(cmds) != 1 {
		t.Fatalf("指令数 = %d，want 1（裁剪外的零高笔画应被丢弃，裁剪内的应保留）", len(cmds))
	}
	if cmds[0].Op != OpStrokePath {
		t.Fatalf("指令 = %v，want OpStrokePath", cmds[0].Op)
	}
	if want := geom.RectLTRB(90.4, 126.4, 99.6, 127.6); cmds[0].Rect != want {
		t.Fatalf("描边设备矩形 = %v，want %v", cmds[0].Rect, want)
	}
}
