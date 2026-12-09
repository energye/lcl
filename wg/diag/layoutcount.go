package diag

import (
	"fmt"
	"strings"
	"time"

	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
)

// ── --layout-count ──────────────────────────────────────────────────
//
// 布局计算计数诊断：验证布局协议复杂度。旧的"先量后排"两阶段协议在
// 嵌套 fillWidth 链下每层两套约束交替，子树整棵重排，工作量按 2^深度
// 增长（calendar-antd-parity 轮实测 doc 页单帧 6,809,784 次 / 1512 节点）。
// 单遍协议（layout-single-pass）目标：单帧 computes ≤ 2×节点数。
//
// T0 起本步骤只输出基线；T2 的线性断言在 scene 单测（TestLayoutCountLinear），
// T7 转常驻门禁步骤。

// LayoutCountCase 是单场景的布局计数结果。
type LayoutCountCase struct {
	Name      string
	Nodes     int
	Computes  uint64
	CacheHits uint64
	ByKind    [scene.KindCount]uint64
	Elapsed   time.Duration
}

// LayoutCountResult 是 --layout-count 的汇总。
type LayoutCountResult struct {
	Cases   []LayoutCountCase
	Elapsed time.Duration
}

// Ratio 返回 computes/节点数（协议复杂度指标；单遍目标 ≤2）。
func (c LayoutCountCase) Ratio() float64 {
	if c.Nodes <= 0 {
		return 0
	}
	return float64(c.Computes) / float64(c.Nodes)
}

// String 返回可读摘要。
func (r LayoutCountResult) String() string {
	s := fmt.Sprintf("layout-count: %d 场景，用时 %v\n", len(r.Cases), r.Elapsed)
	for _, c := range r.Cases {
		st := scene.LayoutStats{Computes: c.Computes, CacheHits: c.CacheHits, ByKind: c.ByKind}
		s += fmt.Sprintf("  %-24s 节点 %4d  比值 %7.1f×  用时 %-10v  %s\n",
			c.Name, c.Nodes, c.Ratio(), c.Elapsed, st)
	}
	return s
}

// LayoutCount 跑布局计数诊断（depth = fill 链嵌套层数，<=0 取 12）。
func LayoutCount(depth int) (LayoutCountResult, error) {
	if depth <= 0 {
		depth = 12
	}
	began := time.Now()
	var res LayoutCountResult

	runCase := func(name string, root *scene.Node, c scene.Constraints) {
		nodes := root.Count()
		scene.ResetLayoutStats()
		scene.SetLayoutCountEnabled(true)
		t0 := time.Now()
		root.Layout(c)
		elapsed := time.Since(t0)
		scene.SetLayoutCountEnabled(false)
		st := scene.LayoutStatsSnapshot()
		res.Cases = append(res.Cases, LayoutCountCase{
			Name: name, Nodes: nodes,
			Computes: st.Computes, CacheHits: st.CacheHits,
			ByKind: st.ByKind, Elapsed: elapsed,
		})
	}

	// ① 深 fillWidth 链：复刻 doc 页"舞台 → 行 → 日历填充路径"的容器
	// 交替形态（横向行/纵向列/带内距盒/值行，每层 SetFillWidth）。
	runCase(fmt.Sprintf("fill-chain-%d", depth), fillChainTree(depth),
		scene.TightConstraints(geom.Sz(1080, 1100)))

	// ② 布局矩阵逐例计数（diag --layout 的 20+ 组场景的协议成本基线）。
	for _, c := range layoutCases() {
		runCase("matrix/"+c.name, c.build(), c.cons)
	}

	res.Elapsed = time.Since(began)

	// 常驻门禁（协议不变量 3）：任何场景单帧 computes ≤ 2×nodes。
	// 深 fill 链（fill-chain-N）是历史 2^k 重排的 RED→GREEN 用例。
	var over []string
	for _, c := range res.Cases {
		if c.Computes > uint64(2*c.Nodes) {
			over = append(over, fmt.Sprintf("%s=%d>2×%d", c.Name, c.Computes, c.Nodes))
		}
	}
	if len(over) > 0 {
		return res, fmt.Errorf("布局计数超预算（computes>2×nodes）：%s", strings.Join(over, "；"))
	}
	return res, nil
}

// fillChainTree 构建深 fillWidth 链：横向行 / 纵向列 / 带内距盒 / 值行
// 四类容器循环交替，每层 SetFillWidth；叶子为固定排版文本。
//
// 形态取自日历填充路径（日历 root→body→grid→row→cell→box→inner→值行，
// 200 节点/实例内部链 ~6 层 ≈64×），外面再包舞台 Box（padding 语义）。
func fillChainTree(depth int) *scene.Node {
	font := text.DefaultFont(13)
	leafText := func(src string) *scene.Node {
		l := text.LayoutText(src, font, text.Options{})
		return scene.Text(scene.TextSpec{Src: src, Layout: l, Color: geom.RGBA(0, 0, 0)})
	}
	cur := leafText("31")
	for i := 0; i < depth; i++ {
		var n *scene.Node
		switch i % 4 {
		case 0: // 行：横向 Flex（日历 week row / header）
			n = scene.Flex(scene.Horizontal, 0).SetHeight(116)
		case 1: // 盒：纵向 Flex + 左右内距（日历 box）
			n = scene.Flex(scene.Vertical, 0).SetPadding(geom.InLTRB(8, 0, 8, 0))
		case 2: // 内容列：纵向 Flex（日历 grid/body）
			n = scene.Flex(scene.Vertical, 0)
		default: // 值行：横向 Flex + 固定高（日历 valueRow）
			n = scene.Flex(scene.Horizontal, 0).SetHeight(24)
		}
		n.Add(cur)
		cur = n.SetFillWidth(true)
	}
	stage := scene.Box(scene.BoxSpec{}).SetPadding(geom.InLTRB(16, 16, 16, 16))
	stage.Add(cur)
	return stage
}
