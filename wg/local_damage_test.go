package wg

import (
	"bytes"
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
)

func localDamageBytes(c *Container) []byte {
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

func requireFullRepaintEqual(t *testing.T, c *Container, local []byte) {
	t.Helper()
	c.RequestFullRepaint()
	if _, err := c.FrameOnce(); err != nil {
		t.Fatalf("全量重绘帧失败: %v", err)
	}
	full := localDamageBytes(c)
	if !bytes.Equal(local, full) {
		diff := 0
		for i := 0; i < len(local) && i < len(full); i++ {
			if local[i] != full[i] {
				diff++
			}
		}
		t.Fatalf("局部重绘与全量重绘像素不一致（字节差 %d）", diff)
	}
}

func TestContainerLocalPaintDamage(t *testing.T) {
	c := NewHeadless(DefaultOptions())
	defer c.Close()
	c.Resize(400, 300)

	branchA := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 0, 0))}).
		SetSize2(40, 30).SetStackPosition(geom.Pt(20, 30)).SetPositionKeepSize(true)
	branchB := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(0, 0, 255))}).
		SetSize2(40, 30).SetStackPosition(geom.Pt(300, 220)).SetPositionKeepSize(true)
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(250, 250, 250))})
	root.Add(branchA)
	root.Add(branchB)
	c.Mount(root)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	branchA.SetBox(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(0, 200, 0))})
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Presented {
		t.Fatal("局部改色应提交一帧")
	}
	if st.DamageRects != 1 {
		t.Fatalf("单节点改色应只有 1 个伤害矩形，实际 %d: %v", st.DamageRects, st.Damage)
	}
	if st.DamageArea > 42*32+4 {
		t.Fatalf("单节点改色伤害面积 = %v，应收敛到节点+bleed（~1344）", st.DamageArea)
	}
	wantA := branchA.BoundsInRoot().Expand(1)
	if !wantA.ContainsRect(st.Damage) {
		t.Fatalf("伤害矩形 %v 应覆盖节点 %v", st.Damage, wantA)
	}
	local := localDamageBytes(c)

	// 两个不相邻节点同时变化：必须按多矩形提交且面积收敛。
	branchA.SetBox(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(10, 10, 10))})
	branchB.SetBox(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(240, 200, 0))})
	st, err = c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if st.DamageRects < 2 {
		t.Fatalf("两个不相邻脏区应按多矩形提交，实际 %d: %v", st.DamageRects, st.Damage)
	}
	if st.DamageArea > 2*(42*32+4) {
		t.Fatalf("两个小节点变化伤害面积 = %v，应保持两块局部面积", st.DamageArea)
	}
	local = localDamageBytes(c)
	requireFullRepaintEqual(t, c, local)
}

func TestContainerLocalLayoutDamagePixelOracle(t *testing.T) {
	opts := DefaultOptions()
	opts.DisableMoveBlit = true
	c := NewHeadless(opts)
	defer c.Close()
	c.Resize(320, 240)

	a := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 0, 0))}).SetSize2(30, 10)
	b := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(0, 0, 255))}).SetSize2(30, 10)
	col := scene.Flex(scene.Vertical, 4)
	col.Add(a)
	col.Add(b)
	branch := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(0, 180, 0))}).
		SetSize2(80, 80).SetStackPosition(geom.Pt(20, 20)).SetPositionKeepSize(true)
	branch.Add(col)
	other := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(200, 200, 0))}).
		SetSize2(60, 60).SetStackPosition(geom.Pt(200, 40)).SetPositionKeepSize(true)
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(250, 250, 250))})
	root.Add(branch)
	root.Add(other)
	c.Mount(root)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	oldB := b.BoundsInRoot()
	a.SetSize2(30, 30)
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Presented {
		t.Fatal("局部布局变化应提交一帧")
	}
	newB := b.BoundsInRoot()
	if newB.Min.Y <= oldB.Min.Y {
		t.Fatalf("兄弟节点应随布局下移: old=%v new=%v", oldB, newB)
	}
	limit := branch.BoundsInRoot().Expand(2)
	if !limit.ContainsRect(st.Damage) {
		t.Fatalf("局部布局伤害 %v 应局限在脏边界子树 %v 内", st.Damage, limit)
	}
	if st.DamageArea > 84*84 {
		t.Fatalf("局部布局伤害面积 = %v，应局限在边界子树面积内", st.DamageArea)
	}
	requireFullRepaintEqual(t, c, localDamageBytes(c))
}

func TestContainerStructuralDamagePixelOracle(t *testing.T) {
	opts := DefaultOptions()
	opts.DisableMoveBlit = true
	c := NewHeadless(opts)
	defer c.Close()
	c.Resize(320, 240)

	child := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 0, 0))}).
		SetSize2(20, 20).SetStackPosition(geom.Pt(5, 5)).SetPositionKeepSize(true)
	branch := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(0, 160, 0))}).
		SetSize2(80, 60).SetStackPosition(geom.Pt(30, 30)).SetPositionKeepSize(true)
	branch.Add(child)
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(250, 250, 250))})
	root.Add(branch)
	c.Mount(root)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	limit := branch.BoundsInRoot().Expand(2)

	branch.Remove(child)
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Presented || !limit.ContainsRect(st.Damage) {
		t.Fatalf("移除子树伤害应局限在宿主边界内: damage=%v limit=%v presented=%v", st.Damage, limit, st.Presented)
	}
	requireFullRepaintEqual(t, c, localDamageBytes(c))

	added := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(0, 0, 255))}).
		SetSize2(24, 16).SetStackPosition(geom.Pt(30, 20)).SetPositionKeepSize(true)
	branch.Add(added)
	st, err = c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Presented || !limit.ContainsRect(st.Damage) {
		t.Fatalf("新增子树伤害应局限在宿主边界内: damage=%v limit=%v presented=%v", st.Damage, limit, st.Presented)
	}
	requireFullRepaintEqual(t, c, localDamageBytes(c))
}

func TestContainerTransformShadowDamagePixelOracle(t *testing.T) {
	opts := DefaultOptions()
	opts.DisableMoveBlit = true
	c := NewHeadless(opts)
	defer c.Close()
	c.Resize(360, 260)

	moving := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(geom.RGBA(255, 0, 0)),
		Shadow: &scene.ShadowSpec{Dx: 3, Dy: 3, Blur: 4, Spread: 1, Color: geom.RGBAa(0, 0, 0, 90)},
	}).SetSize2(30, 30).SetStackPosition(geom.Pt(40, 40)).SetPositionKeepSize(true)
	other := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(0, 0, 255))}).
		SetSize2(50, 50).SetStackPosition(geom.Pt(250, 150)).SetPositionKeepSize(true)
	root := scene.Box(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(250, 250, 250))})
	root.Add(moving)
	root.Add(other)
	c.Mount(root)
	if _, err := c.FrameOnce(); err != nil {
		t.Fatal(err)
	}

	oldPB := moving.SubtreePaintBoundsInRoot()
	moving.SetTransform(geom.Translate(80, 60))
	st, err := c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Presented {
		t.Fatal("变换变化应提交一帧")
	}
	if st.DamageArea > 360*260/4 {
		t.Fatalf("变换局部伤害面积 = %v，不应整屏重绘", st.DamageArea)
	}
	if !st.Damage.ContainsRect(oldPB.RoundOut()) && st.DamageRects == 1 {
		t.Fatalf("变换伤害未覆盖旧阴影范围: damage=%v old=%v", st.Damage, oldPB.RoundOut())
	}
	requireFullRepaintEqual(t, c, localDamageBytes(c))

	// 去掉阴影：旧阴影外扩区域必须被旧伤害覆盖，不得残留。
	moving.SetBox(scene.BoxSpec{Fill: scene.Solid(geom.RGBA(255, 0, 0))})
	st, err = c.FrameOnce()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Presented {
		t.Fatal("去阴影应提交一帧")
	}
	if st.DamageArea > 360*260/4 {
		t.Fatalf("去阴影局部伤害面积 = %v，不应整屏重绘", st.DamageArea)
	}
	requireFullRepaintEqual(t, c, localDamageBytes(c))
}
