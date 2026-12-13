package composite

import (
	"testing"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
)

// gather 的深度口径必须与 builder 一致：**层嵌套深度**（只有开层节点才
// 让子级 +1），不是节点树深度。节点树深 ≥ maxDepth 处开层的带阴影节点，
// 其祖先必须标 hasLayer；否则父级会被错误当作"无层子树"缓存，而录制趟
// 仍会为它开层（boundary 内部 closePicture→Restart 换表），快照截残，
// 重放时整段文字丢失（真窗实证：doc 页头 Segmented 选中项阴影在第 8 层。
// 旧实现按节点深度判定，父级被缓存后"开日期面板 → 标题与主题按钮消失"）。
func TestGatherDeepBoundaryMarksAncestor(t *testing.T) {
	root := scene.Stack()
	cur := root
	// 10 层普通盒：节点深度 10，但层深度始终 0（无 reason）。
	for i := 0; i < 10; i++ {
		n := scene.Box(scene.BoxSpec{})
		cur.Add(n)
		cur = n
	}
	// 第 11 层：带模糊阴影 → builder 在层深度 0 < MaxDepth 处开层。
	shadow := scene.Box(scene.BoxSpec{
		Fill:   scene.Solid(geom.RGBA(255, 255, 255)),
		Shadow: &scene.ShadowSpec{Dx: 0, Dy: 1, Blur: 3, Color: geom.RGBAa(0, 0, 0, 40)},
	})
	shadow.SetSize2(30, 20)
	cur.Add(shadow)
	root.Layout(scene.TightConstraints(geom.Sz(100, 100)))

	infos := map[*scene.Node]nodeInfo{}
	info := gather(root, 0, 8, infos)
	if !info.hasLayer {
		t.Fatal("节点深度>8 处开层的子树未被标 hasLayer（gather 误用节点树深度）")
	}
	if !infos[root].hasLayer {
		t.Fatal("root 摘要未继承深层 hasLayer")
	}
}
