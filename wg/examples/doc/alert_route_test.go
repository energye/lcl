package doc

import (
	"testing"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/ui"
	"github.com/energye/lcl/wg/widgets"
)

func alertRoutePage() Meta {
	rows := make([]APIRow, 0, 20)
	for i := 0; i < 20; i++ {
		rows = append(rows, APIRow{
			Name: "Type", Type: "AlertType", Default: "AlertAuto",
			Desc: "提示语义类型：零值 AlertAuto 未指定，默认 info；banner 形态默认 warning；可选 info/success/warning/error，决定语义底/边框/图标颜色。",
		})
	}
	alert := &widgets.Alert{Type: widgets.AlertSuccess, Message: "平滑卸载提示", Closable: true, Width: 420}
	return Meta{
		ID: "alertroute", Title: "Alert", Group: GroupFeedback,
		What: []string{"长文本 API 表下方有足够内容，验证 Alert 悬停与关闭只重绘局部区域。"},
		Demos: []Demo{{Title: "平滑地卸载", Note: "本地路径回归", Build: func(ctx *ui.BuildContext) ui.Widget {
			col := scene.Flex(scene.Vertical, 10)
			col.Add(ctx.Build(alert))
			col.Add(ctx.Build(&widgets.Label{Text: "关闭后下方内容上移"}))
			return Node(func(*ui.BuildContext) *scene.Node { return col })
		}}},
		API: rows,
	}
}

func mountAlertRoute(t *testing.T, h float32) (*wg.Container, *scene.Node) {
	t.Helper()
	c := wg.NewHeadless(wg.DefaultOptions())
	t.Cleanup(c.Close)
	c.Resize(1080, int(h))
	c.MountWidget(Page(alertRoutePage()))
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	var closeN *scene.Node
	c.Walk(func(n *scene.Node) bool {
		if n.HitSpec().Label == "alert-close" && closeN == nil {
			closeN = n
		}
		return true
	})
	if closeN == nil {
		t.Fatal("未找到 alert-close")
	}
	return c, closeN
}

func alertSnapshotBytes(c *wg.Container) []byte {
	b := c.Snapshot()
	if b == nil {
		return nil
	}
	out := make([]byte, 0, b.W()*b.H()*4)
	for y := 0; y < b.H(); y++ {
		row := b.Row(y)
		for x := 0; x < b.W(); x++ {
			p := row[x]
			out = append(out, byte(p), byte(p>>8), byte(p>>16), byte(p>>24))
		}
	}
	return out
}

func alertPixelDiff(a, b []byte) int {
	if len(a) != len(b) {
		return -1
	}
	n := 0
	for i := 0; i+3 < len(a); i += 4 {
		if a[i] != b[i] || a[i+1] != b[i+1] || a[i+2] != b[i+2] {
			n++
		}
	}
	return n
}

func TestAlertHoverLocalDamage(t *testing.T) {
	c, closeN := mountAlertRoute(t, 900)
	cp := closeN.BoundsInRoot().Center()
	seq := c.RouteViolationSeq()
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerMove, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: cp, PosRoot: cp, Time: time.Now(),
	})
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if st.DamageArea > 1080*900*0.2 {
		t.Fatalf("Alert 关闭按钮悬停触发大面积重绘: area=%v rects=%d", st.DamageArea, st.DamageRects)
	}
	if vs := c.RouteViolationsSince(seq); len(vs) != 0 {
		t.Fatalf("Alert 悬停不应产生局部路径违规: %+v", vs)
	}
	local := alertSnapshotBytes(c)
	c.RequestFullRepaint()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	full := alertSnapshotBytes(c)
	if d := alertPixelDiff(local, full); d != 0 {
		t.Fatalf("Alert 悬停后局部重绘与全量重绘不一致: diff=%d", d)
	}
}

func TestAlertUnloadIncrementalMatchesFull(t *testing.T) {
	c, closeN := mountAlertRoute(t, 760)
	baseLocal := alertSnapshotBytes(c)
	c.RequestFullRepaint()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	if d := alertPixelDiff(baseLocal, alertSnapshotBytes(c)); d != 0 {
		t.Fatalf("关闭前基线局部与全量不一致: diff=%d", d)
	}
	seq := c.RouteViolationSeq()
	cp := closeN.BoundsInRoot().Center()
	now := time.Now()
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerDown, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Buttons: input.ButtonLeft, ClickCount: 1, Pos: cp, PosRoot: cp, Time: now,
	})
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerUp, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: cp, PosRoot: cp, Time: now.Add(30 * time.Millisecond),
	})
	for i := 0; i < 45; i++ {
		time.Sleep(20 * time.Millisecond)
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 5; i++ {
		if _, err := c.FrameOnce(); err != nil {
			t.Fatal(err)
		}
	}
	if vs := c.RouteViolationsSince(seq); len(vs) != 0 {
		t.Fatalf("Alert 关闭卸载不应产生局部路径违规: %+v", vs)
	}
	local := alertSnapshotBytes(c)
	c.RequestFullRepaint()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}
	full := alertSnapshotBytes(c)
	if d := alertPixelDiff(local, full); d != 0 {
		t.Fatalf("Alert 关闭上移后局部重绘与全量重绘不一致（疑似右侧残留）: diff=%d", d)
	}
}
