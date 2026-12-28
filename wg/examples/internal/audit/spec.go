// spec 执行器：解释声明式测试计划（spec.json）。
//
// 规范见 docs/wg-engine/06-COMPONENT-TEST-SPEC.md。设计边界：
//   - 只用可观测信号：命中树（label/文本/bounds）、合成缓冲像素、焦点、
//     浮层计数、页面滚动偏移；
//   - 禁止绝对坐标：定位靠 label+文本锚点，元素内位置用 frac（0–1）；
//   - 模板优先：交互元素的标准断言集（toggle/disabled-no-op/…）在这里
//     展开，窗级 spec 只写本窗特有预期。
package audit

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/host"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/platform/windows"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/theme"
)

// ── 模型 ────────────────────────────────────────────────────────────

// Spec 是一个功能窗的声明式测试计划。
type Spec struct {
	ID         string          `json:"id,omitempty"`
	Structure  *SpecStructure  `json:"structure,omitempty"`
	Sections   []SpecSection   `json:"sections,omitempty"`
	Exemptions []SpecExemption `json:"exemptions,omitempty"`
}

// SpecStructure 是页面骨架断言（L1）。
type SpecStructure struct {
	Sections    []string `json:"sections,omitempty"`    // demo 卡标题必须存在
	APIRows     int      `json:"apiRows,omitempty"`     // API 表行数下限（封顶 12，虚拟化窗口）
	MinElements int      `json:"minElements,omitempty"` // 全树可交互节点计数下限
}

// SpecSection 对应一张 demo 卡。
type SpecSection struct {
	Name  string     `json:"name"`
	Cases []SpecCase `json:"cases,omitempty"`
}

// SpecCase 是一条用例。
type SpecCase struct {
	Name   string          `json:"name"`
	Target *SpecTarget     `json:"target,omitempty"`
	Given  []SpecGiven     `json:"given,omitempty"`
	When   []SpecAction    `json:"when,omitempty"`
	Then   []SpecAssertion `json:"then,omitempty"`
}

// SpecTarget 是定位锚。
type SpecTarget struct {
	Label    string `json:"label"`
	Text     string `json:"text,omitempty"` // 节点子树内文本子串
	Disabled *bool  `json:"disabled,omitempty"`
	Index    int    `json:"index,omitempty"` // 同锚第 n 个（树序）
}

// SpecGiven 是前置步骤。
type SpecGiven struct {
	ScrollTo      string      `json:"scrollTo,omitempty"`
	CloseOverlays *bool       `json:"closeOverlays,omitempty"`
	Focus         *SpecTarget `json:"focus,omitempty"`
}

// SpecAction 是一次操作。
type SpecAction struct {
	Click     *SpecClick `json:"click,omitempty"`
	Hover     *SpecClick `json:"hover,omitempty"`
	Drag      *SpecDrag  `json:"drag,omitempty"`
	TypeText  string     `json:"typeText,omitempty"`
	Key       string     `json:"key,omitempty"`
	Wheel     *float32   `json:"wheel,omitempty"`
	WheelAxis string     `json:"wheelAxis,omitempty"` // "x"=横向滚轮（Delta.X）
	WheelAt   *SpecClick `json:"wheelAt,omitempty"`   // 滚轮注入位置（目标内 frac；默认固定点）
	MoveOut   bool       `json:"moveOut,omitempty"`
	Wait      int        `json:"wait,omitempty"` // 毫秒（Tooltip 悬停延迟等）
	// Clear 清空目标输入框（click 聚焦+全选+Delete——Input 值跨 case
	// 残留的根治；多 case 复用同一表单时 typeText 是追加语义）。
	Clear *SpecTarget `json:"clear,omitempty"`
	// Paste 写剪贴板后发送 Ctrl+V（真实粘贴命令路径）。文本由
	// Prefix+Unit×Repeat+Suffix 生成，避免在 spec 里内联数千字面量。
	Paste *SpecPaste `json:"paste,omitempty"`
}

// SpecPaste 生成剪贴板文本并粘贴到当前焦点控件。
type SpecPaste struct {
	Prefix string `json:"prefix,omitempty"`
	Unit   string `json:"unit,omitempty"`
	Repeat int    `json:"repeat,omitempty"`
	Suffix string `json:"suffix,omitempty"`
}

// Text 生成粘贴文本。
func (p *SpecPaste) Text() string {
	return p.Prefix + strings.Repeat(p.Unit, p.Repeat) + p.Suffix
}

// SpecClick 是点击/悬停位置（目标锚内的 frac，默认中心；Target 可覆盖锚）。
type SpecClick struct {
	Frac   []float32   `json:"frac,omitempty"`
	Target *SpecTarget `json:"target,omitempty"`
	// Count 是点击次数（2=双击选词、3=三击选行；默认 1）。
	Count int `json:"count,omitempty"`
	// Button 是点击键（"right"=右键，默认左键）。
	Button string `json:"button,omitempty"`
}

// SpecDrag 在目标锚内从 From 拖到 To（frac 相对目标 bounds）。
type SpecDrag struct {
	Target *SpecTarget `json:"target,omitempty"`
	From   []float32   `json:"from,omitempty"`
	To     []float32   `json:"to,omitempty"`
}

// SpecAssertion 是一条断言。
type SpecAssertion struct {
	Kind     string      `json:"kind"`
	Target   *SpecTarget `json:"target,omitempty"`
	Of       *SpecTarget `json:"of,omitempty"`
	Count    int         `json:"count,omitempty"`
	Scope    string      `json:"scope,omitempty"`
	Expect   any         `json:"expect,omitempty"`
	Tol      *float64    `json:"tol,omitempty"`
	MinRatio *float64    `json:"minRatio,omitempty"`
	TolPeak  *float64    `json:"tolPeak,omitempty"`
	Frac     []float32   `json:"frac,omitempty"`
	Template string      `json:"template,omitempty"`

	// geometry
	RightOf       *SpecTarget `json:"rightOf,omitempty"`
	Below         *SpecTarget `json:"below,omitempty"`
	WidthAtLeast  float32     `json:"widthAtLeast,omitempty"`
	HeightAtLeast float32     `json:"heightAtLeast,omitempty"`
	WidthBetween  []float32   `json:"widthBetween,omitempty"`
	// XBetween 根坐标 Min.X 落区间（冻结列"不随横向滚动"验证——
	// 滚动前后单元格 Min.X 都应留在视口左缘区间）。
	XBetween      []float32 `json:"xBetween,omitempty"`
	HeightBetween []float32 `json:"heightBetween,omitempty"`
	CenterYWithin []float32 `json:"centerYWithin,omitempty"`
	InViewport    bool      `json:"inViewport,omitempty"`
	// YAnchor 垂直锚定：target 顶边 = ref 顶边 + yDelta（吸顶几何）。
	YAnchor *SpecTarget `json:"yAnchor,omitempty"`
	// YBottomAnchor 底部锚定：target 顶边 = ref 底边 - yDelta（吸底几何）。
	YBottomAnchor *SpecTarget `json:"yBottomAnchor,omitempty"`
	YDelta        float64     `json:"yDelta,omitempty"`
	// XAnchor 水平锚定：target 左边 = ref 左边 + xDelta（嵌套缩进/墨条对齐）。
	XAnchor *SpecTarget `json:"xAnchor,omitempty"`
	XDelta  float64     `json:"xDelta,omitempty"`

	// overlay / scroll / text
	Band        string   `json:"band,omitempty"`
	Delta       *float32 `json:"delta,omitempty"`
	MinDelta    *float32 `json:"minDelta,omitempty"`
	Text        string   `json:"text,omitempty"`
	NotContains bool     `json:"notContains,omitempty"` // text 断言的反向模式：断言节点子树不含该文本

	// borderWidth
	ExpectWidth int `json:"expectWidth,omitempty"`
	// centeredIn/sideIn 的参照锚
	Ref *SpecTarget `json:"ref,omitempty"`
	// Side 是 sideIn 的方位：right/left（被测元素中心相对参照中心的水平侧）
	Side string `json:"side,omitempty"`
	// GapExpect 是 gapBetween 的期望水平间距（默认 8）
	GapExpect *float64 `json:"gapExpect,omitempty"`
}

// SpecExemption 是显式豁免（antd 语义下正确但无视觉变化的行为）。
type SpecExemption struct {
	Case   string `json:"case"`
	Reason string `json:"reason,omitempty"`
}

// ParseSpec 解析 spec.json。
func ParseSpec(data []byte) (*Spec, error) {
	var s Spec
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// ── 执行器 ──────────────────────────────────────────────────────────

type specRunner struct {
	c       *wg.Container
	outDir  string
	rep     *Report
	covered map[string]bool

	start      *image.RGBA // case 起始帧（colorDelta / 往返对照）
	startOff   float32     // case 起始页面滚动偏移
	startInner float32     // case 起始"目标最近滚动祖先"偏移（innerScroll 断言）
	caseBounds geom.Rect   // case target 的初始位置（点击改变文本后的回退锚）
}

// pxNow 返回当前 DIP→物理像素（容器 DeviceScale）。**实时读取**：spec 用例
// 可中途改缩放（运行时 zoom 控件），像素采样坐标必须跟着变；点击/滚动
// 注入仍是 DIP。<=0 视为 1。
func (r *specRunner) pxNow() float32 {
	s := r.c.DeviceScale()
	if !(s > 0) {
		return 1
	}
	return s
}

// pxr 把 DIP 矩形换算到物理像素（S=1 原样，零误差）。
func (r *specRunner) pxr(v geom.Rect) geom.Rect {
	s := r.pxNow()
	if !(s > 1) || v.IsEmpty() {
		return v
	}
	return geom.RectLTRB(v.Min.X*s, v.Min.Y*s, v.Max.X*s, v.Max.Y*s)
}

// pxp 把 DIP 点换算到物理像素。
func (r *specRunner) pxp(x, y float32) (float32, float32) {
	s := r.pxNow()
	if !(s > 1) {
		return x, y
	}
	return x * s, y * s
}

// runSpecModel 执行整份 spec，返回被用例覆盖的标签集合（供启发式兜底跳过）。
func runSpecModel(c *wg.Container, rep *Report, outDir string, spec *Spec) map[string]bool {
	r := &specRunner{c: c, outDir: outDir, rep: rep, covered: map[string]bool{}}
	r.runStructure(spec.Structure)
	exempt := map[string]bool{}
	for _, ex := range spec.Exemptions {
		exempt[ex.Case] = true
	}
	for _, sec := range spec.Sections {
		for _, cs := range sec.Cases {
			if exempt[cs.Name] {
				rep.Findings = append(rep.Findings, Finding{Element: cs.Name, Check: "豁免",
					OK: true, Detail: "spec exemptions（正确但无视觉变化）"})
				continue
			}
			r.runCase(cs)
		}
	}
	return r.covered
}

func (r *specRunner) add(caseName, check string, ok bool, detail string) {
	r.rep.Findings = append(r.rep.Findings, Finding{Element: caseName, Check: check, OK: ok, Detail: detail})
	if !ok {
		r.rep.Failed++
		r.rep.SpecFailed++
		if os.Getenv("AUDIT_SHOTS") != "" {
			savePNG(grab(r.c), filepath.Join(r.outDir, fmt.Sprintf("fail-spec-%03d.png", len(r.rep.Findings))))
		}
	}
}

// specActionLabel 返回动作的短标签（局部路径断言的步骤名用）。
func specActionLabel(a SpecAction) string {
	switch {
	case a.Click != nil:
		return "click"
	case a.Hover != nil:
		return "hover"
	case a.Drag != nil:
		return "drag"
	case a.TypeText != "":
		return "typeText"
	case a.Clear != nil:
		return "clear"
	case a.Paste != nil:
		return "paste"
	case a.Key != "":
		return "key(" + a.Key + ")"
	case a.Wheel != nil:
		return "wheel"
	case a.WheelAt != nil:
		return "wheelAt"
	case a.MoveOut:
		return "moveOut"
	case a.Wait > 0:
		return fmt.Sprintf("wait(%dms)", a.Wait)
	}
	return "action"
}

// reportRoute 检查游标之后新增的局部路径违规（非必要整屏失效/根重建/
// 过度伤害），有则按步骤聚合为一条失败 finding 并推进游标。
func (r *specRunner) reportRoute(caseName, step string, cursor *int) {
	if r.c == nil || cursor == nil {
		return
	}
	vs := r.c.RouteViolationsSince(*cursor)
	if len(vs) == 0 {
		return
	}
	*cursor = vs[len(vs)-1].Seq
	full, root, over := 0, 0, 0
	for _, v := range vs {
		if v.Kind&wg.RouteFullInvalidate != 0 {
			full++
		}
		if v.Kind&wg.RouteRootRebuild != 0 {
			root++
		}
		if v.Kind&wg.RouteOverDamage != 0 {
			over++
		}
	}
	last := vs[len(vs)-1]
	detail := fmt.Sprintf("step=%s 违规 %d 帧（整屏失效 %d · 根重建 %d · 过度伤害 %d）；最近 frame=%d kind=%s cause=%s",
		step, len(vs), full, root, over, last.Frame, last.Kind, last.Cause)
	if last.RootWidget != "" {
		detail += " root=" + last.RootWidget
	}
	detail += fmt.Sprintf(" damage=%.1f%%(%d块)", last.DamageRatio*100, last.DamageRects)
	if last.SpillRects > 0 || last.SpillArea > 0 {
		detail += fmt.Sprintf(" spill=%.1f%%(%d块)", last.SpillRatio*100, last.SpillRects)
	}
	r.add(caseName, "局部路径", false, detail)
}

// ── 结构断言（L1）────────────────────────────────────────────────────

func (r *specRunner) runStructure(st *SpecStructure) {
	if st == nil {
		return
	}
	for _, title := range st.Sections {
		found := false
		r.c.Walk(func(n *scene.Node) bool {
			if n.Kind() == scene.KindText {
				if sp := n.Text(); sp != nil && sp.Src == title {
					found = true
					return false
				}
			}
			return true
		})
		r.add("structure", "demo 卡", found, "标题："+title)
	}
	if st.APIRows > 0 {
		want := st.APIRows
		if want > 12 { // API 表虚拟化，可见窗口约 12 行
			want = 12
		}
		got := r.countNodes(SpecTarget{Label: "api-row"})
		r.add("structure", "API 表", got >= want, fmt.Sprintf("api-row %d ≥ %d", got, want))
	}
	if st.MinElements > 0 {
		got := 0
		r.c.Walk(func(n *scene.Node) bool {
			if _, ok := interactiveLabels[n.HitSpec().Label]; ok {
				got++
			}
			return true
		})
		r.add("structure", "元素枚举", got >= st.MinElements,
			fmt.Sprintf("可交互节点 %d ≥ %d", got, st.MinElements))
	}
}

// ── 定位 ────────────────────────────────────────────────────────────

func (r *specRunner) locate(t SpecTarget) (*scene.Node, bool) {
	var matches []*scene.Node
	r.c.Walk(func(n *scene.Node) bool {
		h := n.HitSpec()
		if h.Label != t.Label {
			return true
		}
		if t.Disabled != nil && h.Disabled != *t.Disabled {
			return true
		}
		if t.Text != "" && !nodeTextContains(n, t.Text) {
			return true
		}
		matches = append(matches, n)
		return true
	})
	if len(matches) <= t.Index {
		return nil, false
	}
	return matches[t.Index], true
}

func (r *specRunner) countNodes(t SpecTarget) int {
	n := 0
	r.c.Walk(func(nd *scene.Node) bool {
		h := nd.HitSpec()
		if h.Label == t.Label {
			if t.Disabled != nil && h.Disabled != *t.Disabled {
				return true
			}
			if t.Text != "" && !nodeTextContains(nd, t.Text) {
				return true
			}
			n++
		}
		return true
	})
	return n
}

// locateNear 按中心距离就近匹配（点击改变文本后的回退定位）。
func (r *specRunner) locateNear(t SpecTarget, center geom.Point) (*scene.Node, bool) {
	var best *scene.Node
	var bestD float32
	r.c.Walk(func(n *scene.Node) bool {
		h := n.HitSpec()
		if h.Label != t.Label {
			return true
		}
		if t.Disabled != nil && h.Disabled != *t.Disabled {
			return true
		}
		d := dist(n.BoundsInRoot().Center(), center)
		if best == nil || d < bestD {
			best, bestD = n, d
		}
		return true
	})
	if best != nil && bestD < 400 { // 中心距 < 20px
		return best, true
	}
	return nil, false
}

// nodeTextContains 判断子树文本是否包含子串。
func nodeTextContains(n *scene.Node, sub string) bool {
	// 拼接子树全部文本再判断：两字中文按钮被拆成两个 Text 节点
	//（antd letter-spacing 的逐字排版），单节点匹配会漏。
	return strings.Contains(nodeTextAll(n), sub)
}

// nodeTextAll 拼接子树全部文本（断言用，不截断）。
func nodeTextAll(n *scene.Node) string {
	var sb strings.Builder
	n.Walk(func(ch *scene.Node) bool {
		if sp := ch.Text(); sp != nil {
			sb.WriteString(sp.Src)
		}
		return true
	})
	return sb.String()
}

// nodeHasText 目标子树是否含文本节点（typeText 自校验门槛：纯自绘编辑区
// 文本不可观测，跳过自校验/补输，维持旧的固定等待语义）。
func nodeHasText(n *scene.Node) bool {
	if n == nil {
		return false
	}
	found := false
	n.Walk(func(c *scene.Node) bool {
		if c.Text() != nil {
			found = true
		}
		return !found
	})
	return found
}

// truncText 截断诊断文本（失败详情用，避免超长）。
func truncText(s string, max int) string {
	if r := []rune(s); len(r) > max {
		return string(r[:max]) + "…"
	}
	return s
}

func targetDesc(t *SpecTarget) string {
	if t == nil {
		return "nil"
	}
	s := t.Label
	if t.Text != "" {
		s += "[" + t.Text + "]"
	}
	if t.Index > 0 {
		s += fmt.Sprintf("#%d", t.Index)
	}
	return s
}

// ensureVisible 滚动页面直到目标元素落在可视域（visMargin 内）。
func (r *specRunner) ensureVisible(t SpecTarget) bool {
	vh := r.c.Scene().Size().H
	const margin = 48
	// 首选：目标**整段**落在 [margin, vh-margin]（采样矩形不被视口底
	// 截断）。只判"部分相交"会让下缘出界的元素通过，随后采样矩形被
	// 视口截断读到滚动条/背景（card-cover 实例）。
	preferred := func(b geom.Rect) bool {
		if b.H() <= vh-2*margin {
			return b.Min.Y >= margin && b.Max.Y <= vh-margin
		}
		return b.Max.Y > margin && b.Min.Y < vh-margin
	}
	// 兜底：目标整段在**客户区内**（[0,vh]）即采样安全。目标在嵌套
	// 滚动容器/已贴内容末端时，外层滚轮再滚也会"卡住不动"（app 窗
	// page[2] 实例）；只要矩形在客户区内就不会发生采样截断。
	inClient := func(b geom.Rect) bool {
		if b.H() <= vh {
			return b.Min.Y >= 0 && b.Max.Y <= vh
		}
		return b.Max.Y > 0 && b.Min.Y < vh
	}
	last := geom.Rect{}
	stalled := 0
	// 滚轮注入点轮换：固定 (vw−44,400) 可能落在内层滚动（Table/滚动
	// demo）上被吞——滚动饱和后换点重试，全点耗尽才走 inClient 兜底。
	// （Divider 引擎行高修复引起布局位移后，descriptions 竖排长文本卡
	// 目标偶发不可见一次；复跑通过，属注入点脆弱性。）
	vw := r.c.Scene().Size().W
	x := vw - 44
	if x < 8 {
		x = 8
	}
	points := []geom.Point{
		geom.Pt(x, 400),
		geom.Pt(x, 60),
		geom.Pt(x, vh-60),
		geom.Pt(30, vh*0.5),
	}
	pointIdx := 0
	for i := 0; i < 40; i++ {
		n, ok := r.locate(t)
		if !ok {
			return false
		}
		b := n.BoundsInRoot()
		if preferred(b) {
			return true
		}
		if i > 0 && b == last {
			stalled++
			if stalled >= 2 {
				if pointIdx < len(points)-1 {
					pointIdx++
					stalled = 0
				} else {
					break // 滚动饱和（嵌套滚动/内容末端）：走 inClient 兜底
				}
			}
		} else {
			stalled = 0
		}
		last = b
		pt := points[pointIdx]
		// 按距目标距离折算滚轮档位（锚到 margin），长页（Icon 列表 848 项
		// 在代码演示之前）也能一两拍到位，避免固定 3 档×40 拍滚不到底。
		sign := float32(1)
		var need float32
		if b.Min.Y < margin {
			if b.H() > vh-2*margin {
				need = margin - b.Max.Y + 1
				if need <= 0 {
					need = 1
				}
			} else {
				need = margin - b.Min.Y
			}
		} else {
			sign = -1
			if b.H() <= vh-2*margin {
				need = b.Min.Y - margin
			} else {
				need = b.Max.Y - (vh - margin)
			}
			if need <= 0 {
				need = 1
			}
		}
		notch := need / host.WheelStep
		if notch < 3 {
			notch = 3 // 保留最小 3 档，避免小增量被注入点吞掉
		}
		injectWheel(r.c, pt.X, pt.Y, sign*notch)
		time.Sleep(170 * time.Millisecond)
	}
	n, ok := r.locate(t)
	if !ok {
		return false
	}
	return inClient(n.BoundsInRoot())
}

// settleFrames 等待动作触发的重建落帧，直到 max 超时。
//
// 高负载全量串行回归下"动作→重建→呈现"偶发超出固定 sleep，采样读到
// 旧帧（聚焦边框读成 hover 色、像素占比 0.000 等）；一次动作触发的整树
// 重建在高负载下常跨两帧（重建帧 + 呈现帧），因此要求帧号前进两拍。
//
// 关键约束：帧泵是**按需装填**的（C14），没有待处理请求时根本不会有
// 新帧。此前"硬等帧号前进、两轮各自超时"在静止窗上空转到 max
// （单次 click→断言白耗 1.5–2.4s，把 message 3s TTL 的断言顶到过期，
// 全量门禁负载下判"浮层 0"的实证）。改为握手式：两拍未满且
// FramePending 为假时，留 30ms 确认窗（覆盖 AfterFunc(0) 延迟装帧）
// 即可返回；有请求/有动画时照常等帧。
func settleFrames(c *wg.Container, max time.Duration) {
	deadline := time.Now().Add(max)
	start := c.PresentStats().Frames
	for time.Now().Before(deadline) {
		if c.PresentStats().Frames-start >= 2 {
			return
		}
		if !c.FramePending() {
			time.Sleep(30 * time.Millisecond)
			if !c.FramePending() && c.PresentStats().Frames-start < 2 {
				return
			}
			continue
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// clickPoint 计算点击位置（目标锚 bounds 内 frac，默认中心）。
func clickPoint(b geom.Rect, frac []float32) geom.Point {
	if len(frac) != 2 {
		return geom.Point{X: (b.Min.X + b.Max.X) / 2, Y: (b.Min.Y + b.Max.Y) / 2}
	}
	return geom.Point{X: b.Min.X + b.W()*frac[0], Y: b.Min.Y + b.H()*frac[1]}
}

// stablePoint 等目标 bounds 连续两拍一致后返回点击/悬停点。
//
// 全量串行末端高负载下，上一动作的重建/滚动惯性可能在本动作 locate 之后
// 才落定；直接读 BoundsInRoot 会按旧坐标注入，点到邻居或空白（input
// hover/focus 边框不转色的偶发实证）。这里每拍 settle 一帧后重取，直到
// 坐标稳定；不改变断言，只保证注入点与当前布局一致。
func (r *specRunner) stablePoint(t SpecTarget, frac []float32) (geom.Point, bool) {
	n, ok := r.locate(t)
	if !ok {
		return geom.Point{}, false
	}
	last := n.BoundsInRoot()
	for i := 0; i < 4; i++ {
		if i > 0 {
			settleFrames(r.c, 60*time.Millisecond)
		}
		n2, ok2 := r.locate(t)
		if !ok2 {
			continue
		}
		cur := n2.BoundsInRoot()
		if cur == last {
			return clickPoint(cur, frac), true
		}
		last = cur
	}
	return clickPoint(last, frac), true
}

// clickPointIntoView 返回可注入的点击点：点不在客户区时先滚动。
//
// ensureVisible 只要求目标与视口**相交**——满屏高控件（万行 TextArea）
// 只露一条边就通过，但默认点击点（bounds 中心）可能远在视口外，注入被
// 容器整体丢弃（droppedInput，textarea 满屏 demo 实证：中心 y≈1500 >
// 视口 1069）。这里以实际注入点为口径继续滚动到可点击区。
func (r *specRunner) clickPointIntoView(t SpecTarget, frac []float32) (geom.Point, bool) {
	vh := r.c.Scene().Size().H
	// 可注入 = 窗口边距内 且 命中测试有节点。doc 页"部分可见底行"的中心
	// 点可能在滚动视口裁剪之外（页底 padding 32），此时 HitTest 为空、
	// 点击静默落到空处（Calendar 农历卡加页后底部相邻月格 01 实测）；
	// 语义命中判定会让它继续滚动直到点真正落在内容上。不能用固定底
	// 边距（vh−40）：app/drawer 等全屏布局的底部按钮合法可点。
	injectable := func(p geom.Point) bool {
		if p.Y < 8 || p.Y > vh-8 {
			return false
		}
		return !input.HitTest(r.c.Scene(), p).Empty()
	}
	p, ok := r.stablePoint(t, frac)
	if !ok {
		return geom.Point{}, false
	}
	for i := 0; i < 40 && !injectable(p); i++ {
		n, okN := r.locate(t)
		if !okN {
			return geom.Point{}, false
		}
		notch := float32(-3) // 负=向下滚（与 injectWheel 注释一致）
		if p.Y < 8 {
			notch = 3
		}
		x, y, okW := r.wheelPointFor(n)
		if !okW {
			return geom.Point{}, false
		}
		injectWheel(r.c, x, y, notch)
		time.Sleep(170 * time.Millisecond)
		p2, ok2 := r.stablePoint(t, frac)
		if !ok2 {
			return geom.Point{}, false
		}
		if p2 == p && !injectable(p2) {
			return geom.Point{}, false // 滚到边界/滚轮被吞，点仍不可达
		}
		p = p2
	}
	return p, injectable(p)
}

// wheelPointFor 选一个能让页面滚动的滚轮注入点：尽量贴着目标外沿
// （上/下 6px），命中链不得包含目标子树——满屏 TextArea 会吞掉落在
// 自己身上的滚轮，页面就停住了。
func (r *specRunner) wheelPointFor(avoid *scene.Node) (float32, float32, bool) {
	vw, vh := r.c.Scene().Size().W, r.c.Scene().Size().H
	x := vw - 44
	b := avoid.BoundsInRoot()
	try := func(y float32) bool {
		if y < 30 || y > vh-30 {
			return false
		}
		path := input.HitTest(r.c.Scene(), geom.Pt(x, y))
		return !path.Empty() && !path.Contains(avoid)
	}
	for _, y := range []float32{b.Min.Y - 6, b.Max.Y + 6, 60, vh - 60, vh * 0.5} {
		if try(y) {
			return x, y, true
		}
	}
	return 0, 0, false
}

// hoverTarget 注入合成悬停并校验悬停链命中目标；失效时重新定位重试。
func (r *specRunner) hoverTarget(t SpecTarget, frac []float32) bool {
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			if !r.ensureVisible(t) {
				return false
			}
		}
		p, ok := r.stablePoint(t, frac)
		if !ok {
			return false
		}
		hoverAt(r.c, p.X, p.Y)
		settleFrames(r.c, 400*time.Millisecond)
		time.Sleep(120 * time.Millisecond)
		n, ok := r.locate(t)
		if !ok {
			continue
		}
		d := r.c.Dispatcher()
		if d == nil {
			return false
		}
		chain := d.HoverChain()
		for _, hn := range chain {
			if hn == n || (n.Key() != "" && hn.Key() == n.Key()) {
				return true
			}
		}
	}
	return false
}

// clearTarget 点击目标并校验焦点落在目标子树（目标自身或后代）；未命中
// 重试（至多 3 次）。与 Click 同口径使用 clickPointIntoView：满屏目标的
// 节点中心可能在视口外，直接注入会被丢弃；焦点未落到目标时后续键序列
// 会静默丢给旧焦点（clear 不生效却继续执行）。
func (r *specRunner) clearTarget(t SpecTarget) bool {
	for attempt := 0; attempt < 3; attempt++ {
		p, ok := r.clickPointIntoView(t, nil)
		if !ok {
			return false
		}
		injectDown(r.c, p.X, p.Y)
		time.Sleep(60 * time.Millisecond)
		injectUp(r.c, p.X, p.Y)
		settleFrames(r.c, 600*time.Millisecond)
		time.Sleep(120 * time.Millisecond)
		if r.focusWithin(t) {
			return true
		}
		// 聚焦重建在冷启动/高负载下可能晚于固定等待：再给一拍再判。
		settleFrames(r.c, 300*time.Millisecond)
		time.Sleep(120 * time.Millisecond)
		if r.focusWithin(t) {
			return true
		}
	}
	return false
}

// focusWithin 判断当前焦点节点是否为目标节点或其后代。
func (r *specRunner) focusWithin(t SpecTarget) bool {
	d := r.c.Dispatcher()
	if d == nil {
		return false
	}
	f := d.Focus()
	if f == nil {
		return false
	}
	target, ok := r.locate(t)
	if !ok {
		return false
	}
	for n := f; n != nil; n = n.Parent() {
		if n == target {
			return true
		}
	}
	return false
}

// sendClearKeys 发送全选+删除键序列（Down/Up 完整，避免键态残留）。
func (r *specRunner) sendClearKeys() {
	now := time.Now()
	r.c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeA,
		Mods: input.ModControl, Time: now})
	time.Sleep(40 * time.Millisecond)
	r.c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Code: input.CodeA,
		Mods: input.ModControl, Time: time.Now()})
	r.c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeDelete,
		Time: time.Now()})
	time.Sleep(40 * time.Millisecond)
	r.c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Code: input.CodeDelete,
		Time: time.Now()})
	time.Sleep(100 * time.Millisecond)
}

// inViewport 判断节点是否在可视域内（ensureVisible 同判定口径）。
// 首判 false 时等布局落定再重判一次：浮层刚 Show 时子节点 offset
// 可能未被布局折算（SetStackPosition 只标异步脏），BoundsInRoot 读到
// position 原值会误判越界——布局跑完 offset 折算后坐标才正确。
func (r *specRunner) inViewport(n *scene.Node) bool {
	if !r.inViewportOnce(n) {
		time.Sleep(250 * time.Millisecond)
		return r.inViewportOnce(n)
	}
	return true
}

func (r *specRunner) inViewportOnce(n *scene.Node) bool {
	b := n.BoundsInRoot()
	vh := r.c.Scene().Size().H
	return b.Max.Y > 48 && b.Min.Y < vh-48
}

// ── 用例执行 ────────────────────────────────────────────────────────

// allAssertionsNotContains 判断一个用例的全部断言是否都是 text 的
// notContains 模式——这类用例的目标节点不存在本身就是通过态。
func allAssertionsNotContains(then []SpecAssertion) bool {
	for _, a := range then {
		// text+notContains 与 absent（不存在即通过）同属"反向"断言：
		// 目标定位失败本身就是通过态，ensureVisible 的硬失败与之矛盾。
		ok := (a.Kind == "text" && a.NotContains) || a.Kind == "absent"
		if !ok {
			return false
		}
	}
	return len(then) > 0
}

// settleWaves 等上一条用例点击的 Wave 波纹结束（≤1.4s；无波纹时零等待）。
//
// 波纹是 1.2s 的真实动画：残留光晕会污染下一条"无视觉变化/颜色"断言
// （switch loading no-op 实测 0.058 假失败）。按场景树上的 wave 锚判定，
// 活跃期间泵帧推进动画。
func (r *specRunner) settleWaves() {
	deadline := time.Now().Add(1400 * time.Millisecond)
	for {
		found := false
		r.c.Walk(func(n *scene.Node) bool {
			if n.HitSpec().Label == "wave" {
				found = true
				return false
			}
			return true
		})
		if !found || time.Now().After(deadline) {
			return
		}
		settleFrames(r.c, 100*time.Millisecond)
		time.Sleep(40 * time.Millisecond)
	}
}

func (r *specRunner) runCase(cs SpecCase) {
	name := cs.Name
	if cs.Target != nil {
		r.covered[cs.Target.Label] = true
	}
	r.closeOverlays()
	injectLeave(r.c)
	time.Sleep(120 * time.Millisecond)
	r.settleWaves()

	// 局部路径断言：本 case 的「准备 → 每个操作 → 断言 → 收尾」分别设
	// 违规游标，任何非必要整屏失效/根重建都按步骤归因并阻塞门禁。
	routeCursor := r.c.RouteViolationSeq()
	step := "准备"
	defer func() { r.reportRoute(name, step, &routeCursor) }()

	// 目标默认滚入可视域；记录初始位置（点击可能改变文本，文本锚会失效）。
	// 纯 notContains 用例外（折叠收起后内容节点不存在本身就是通过态，
	// ensureVisible 的硬失败会把它误判为定位错误）。
	allNotContains := cs.Target != nil && cs.Target.Label != "" &&
		len(cs.Then) > 0 && allAssertionsNotContains(cs.Then)
	r.caseBounds = geom.Rect{}
	if cs.Target != nil {
		if !allNotContains && !r.ensureVisible(*cs.Target) {
			r.add(name, "定位", false, "目标不可见："+targetDesc(cs.Target))
			return
		}
		if n, ok := r.locate(*cs.Target); ok {
			r.caseBounds = n.BoundsInRoot()
		}
		// 落定重验：滚轮惯性/延迟重建会让"bounds 判定可见"与"实际呈现的
		// 像素"短暂错位（采样矩形对上一帧像素 → 像素断言随机 0.000）。
		// bounds 连续两次一致才算落定；漂移就重滚。
		for i := 0; i < 4; i++ {
			time.Sleep(150 * time.Millisecond)
			n2, ok2 := r.locate(*cs.Target)
			if !ok2 {
				if allNotContains {
					break // 目标不存在=notContains 的通过态，交断言处理
				}
				return // 重建后目标消失，走常规失败路径
			}
			b2 := n2.BoundsInRoot()
			if b2 == r.caseBounds {
				break
			}
			r.caseBounds = b2
			if !r.ensureVisible(*cs.Target) {
				r.add(name, "定位", false, "落定后目标不可见："+targetDesc(cs.Target))
				return
			}
			if n3, ok3 := r.locate(*cs.Target); ok3 {
				r.caseBounds = n3.BoundsInRoot()
			}
		}
	}
	// 前置。
	for _, g := range cs.Given {
		if g.CloseOverlays != nil && *g.CloseOverlays {
			r.closeOverlays()
		}
		if g.ScrollTo != "" {
			if !r.ensureVisible(SpecTarget{Label: g.ScrollTo}) {
				r.add(name, "定位", false, "scrollTo 不可见："+g.ScrollTo)
				return
			}
		}
		if g.Focus != nil {
			n, ok := r.locate(*g.Focus)
			if !ok {
				r.add(name, "定位", false, "focus 目标不存在："+targetDesc(g.Focus))
				return
			}
			b := n.BoundsInRoot()
			p := clickPoint(b, nil)
			injectDown(r.c, p.X, p.Y)
			injectUp(r.c, p.X, p.Y)
			// 聚焦重建落帧等待（同 click）。
			settleFrames(r.c, 600*time.Millisecond)
			time.Sleep(120 * time.Millisecond)
		}
	}
	// 基线（colorDelta / 往返对照）。
	// 抓基线前先移出指针并等落帧：上一 case 的 injectLeave 之后若鼠标
	// 仍被判定在控件上（或 leave 重建未落帧），基线会抓到"已 hover"的
	// 帧，本 case 再 hover 同一控件时 Enter 不重复触发、像素不变，
	// colorDelta 读到 0.000（button Default hover 偶发实证）。先 Leave
	// 清空 hover 链、等一帧落定，基线必为"无 hover"态。
	injectLeave(r.c)
	f0 := r.c.PresentStats().Frames
	deadline := time.Now().Add(200 * time.Millisecond)
	for r.c.PresentStats().Frames <= f0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	r.start = grab(r.c)
	r.startOff = r.scrollOffset()
	r.startInner = 0
	if cs.Target != nil {
		if n, ok := r.locate(*cs.Target); ok {
			r.startInner = r.nodeScrollOffset(n)
		}
	}

	// 操作。
	r.reportRoute(name, step, &routeCursor)
	for i, act := range cs.When {
		step = fmt.Sprintf("操作%d(%s)", i+1, specActionLabel(act))
		if !r.doAction(name, cs.Target, act) {
			return
		}
		r.reportRoute(name, step, &routeCursor)
	}
	// 断言前统一等落帧：动作（click/hover/键入）触发的重建在高负载全量
	// 回归下"重建→呈现"可能超过固定 sleep，then 采样读到旧帧（input /
	// input-number 聚焦边框读成 hover 色 PrimaryHover 实证）。等帧号
	// 增长 + 余量，作为所有动作后的最后一道保险。
	settleFrames(r.c, 400*time.Millisecond)
	time.Sleep(400 * time.Millisecond)
	step = "收尾"
	r.reportRoute(name, step, &routeCursor)

	// 断言。
	for i, as := range cs.Then {
		step = fmt.Sprintf("断言%d(%s)", i+1, as.Kind)
		r.doAssert(name, cs.Target, as)
		r.reportRoute(name, step, &routeCursor)
	}
	step = "收尾"
	r.closeOverlays()
	injectLeave(r.c)
	time.Sleep(80 * time.Millisecond)
}

// doAction 执行一个操作；返回 false 表示前置失败（已记录）。
func (r *specRunner) doAction(caseName string, def *SpecTarget, a SpecAction) bool {
	switch {
	case a.Click != nil:
		t := def
		if a.Click.Target != nil {
			t = a.Click.Target
		}
		if t == nil {
			r.add(caseName, "操作", false, "click 缺少目标")
			return false
		}
		n, ok := r.locate(*t)
		// 浮层项（Mentions 选项/Select 选项/菜单子项等）可能在上一动作
		// （typeText 触发 @ / hover 展开父面板）之后才出现或落定：高负载
		// 全量串行时浮层 Show→布局可能晚数拍，单次 locate 抢跑会误判
		// "目标不存在/不可见"。轮询等待（最多 2s），不削弱断言，只给
		// 异步出现的浮层项留时间（与 hover 分支同款）。
		if !ok {
			deadline := time.Now().Add(2 * time.Second)
			for !ok && time.Now().Before(deadline) {
				settleFrames(r.c, 300*time.Millisecond)
				time.Sleep(80 * time.Millisecond)
				n, ok = r.locate(*t)
			}
		}
		if !ok {
			r.add(caseName, "操作", false, "click 目标不存在："+targetDesc(t))
			return false
		}
		if !r.inViewport(n) {
			// 长页多卡：操作序列中途的目标可能整体在视口外。先滚入再定位。
			if !r.ensureVisible(*t) {
				r.add(caseName, "操作", false, "click 目标不可见："+targetDesc(t))
				return false
			}
			// 滚动落定：ensureVisible 用注入滚轮，滚动有惯性/布局延迟，
			// 立刻取 bounds 可能读到滚动前的旧坐标，点击落到邻居节点上
			// （input filled 聚焦用例在高负载下点空、占比 0.000 实证）。
			if n2, ok2 := r.locate(*t); ok2 {
				n = n2
			}
			if !r.inViewport(n) {
				time.Sleep(200 * time.Millisecond)
				if n2, ok2 := r.locate(*t); ok2 {
					n = n2
				}
			}
		}
		// 节点与视口相交不代表点击点可注入：超高控件（满屏 TextArea）
		// 只露一条边时中心点可能在视口外。以实际注入点为口径滚动。
		p, ok := r.clickPointIntoView(*t, a.Click.Frac)
		if !ok {
			r.add(caseName, "操作", false, "click 目标点不可达："+targetDesc(t))
			return false
		}
		btn := input.ButtonLeft
		if a.Click.Button == "right" {
			btn = input.ButtonRight
		}
		injectClickBtn(r.c, p.X, p.Y, a.Click.Count, btn)
		// 点击重建落帧等待（高负载下采样读到旧帧——见 settleFrames 注释）。
		settleFrames(r.c, 600*time.Millisecond)
		time.Sleep(120 * time.Millisecond)
	case a.Drag != nil:
		t := def
		if a.Drag.Target != nil {
			t = a.Drag.Target
		}
		if t == nil {
			r.add(caseName, "操作", false, "drag 缺少目标")
			return false
		}
		if _, ok := r.locate(*t); !ok {
			deadline := time.Now().Add(2 * time.Second)
			for time.Now().Before(deadline) {
				settleFrames(r.c, 300*time.Millisecond)
				time.Sleep(60 * time.Millisecond)
				if _, ok = r.locate(*t); ok {
					break
				}
			}
		}
		if n, ok := r.locate(*t); !ok {
			r.add(caseName, "操作", false, "drag 目标不存在："+targetDesc(t))
			return false
		} else if !r.inViewport(n) && !r.ensureVisible(*t) {
			r.add(caseName, "操作", false, "drag 目标不可见："+targetDesc(t))
			return false
		}
		p0, ok := r.clickPointIntoView(*t, a.Drag.From)
		if !ok {
			r.add(caseName, "操作", false, "drag 起点不可达："+targetDesc(t))
			return false
		}
		n, ok := r.locate(*t)
		if !ok {
			r.add(caseName, "操作", false, "drag 目标消失："+targetDesc(t))
			return false
		}
		p1 := clickPoint(n.BoundsInRoot(), a.Drag.To)
		injectDown(r.c, p0.X, p0.Y)
		time.Sleep(40 * time.Millisecond)
		for k := 1; k <= 3; k++ {
			f := float32(k) / 4
			pm := geom.Pt(p0.X+(p1.X-p0.X)*f, p0.Y+(p1.Y-p0.Y)*f)
			r.c.PushEvent(&input.PointerEvent{Kind: input.PointerMove, Pointer: input.MousePointer,
				Device: input.DeviceMouse, Buttons: input.ButtonLeft, Pos: pm, PosRoot: pm, Time: time.Now()})
			time.Sleep(20 * time.Millisecond)
		}
		injectUp(r.c, p1.X, p1.Y)
		settleFrames(r.c, 600*time.Millisecond)
		time.Sleep(120 * time.Millisecond)
	case a.Hover != nil:
		t := def
		if a.Hover.Target != nil {
			t = a.Hover.Target
		}
		if t == nil {
			r.add(caseName, "操作", false, "hover 缺少目标")
			return false
		}
		n, ok := r.locate(*t)
		// 浮层项（如 menu 子菜单孙项）可能在上一动作（hover 展开父面板）
		// 之后才出现/落定：高负载全量串行时面板 Show→布局可能晚数拍。
		// 轮询等待目标出现（最多 2s），再走可见性兜底——不削弱断言，
		// 只是给异步出现的浮层项留时间。
		if !ok {
			deadline := time.Now().Add(2 * time.Second)
			for !ok && time.Now().Before(deadline) {
				settleFrames(r.c, 300*time.Millisecond)
				time.Sleep(80 * time.Millisecond)
				n, ok = r.locate(*t)
			}
		}
		if !ok || !r.inViewport(n) {
			if !r.ensureVisible(*t) {
				r.add(caseName, "操作", false, "hover 目标不可见："+targetDesc(t))
				return false
			}
			n, ok = r.locate(*t)
			if !ok {
				r.add(caseName, "操作", false, "hover 目标不存在："+targetDesc(t))
				return false
			}
		}
		// hover 前等布局稳定后重取目标点：基线/上一动作的重建或滚动惯性
		// 可能尚未落定，按旧坐标 hover 会打偏（input hover 边框不转色）。
		// hover 后校验悬停链确实落在目标上：滚动惯性/延迟重建可能让
		// stablePoint 的坐标在注入后失效（高负载下 input/switch hover
		// 偶发 0 变化的实证）。不成立则重新滚动/定位后再注入，最多 3 次。
		if !r.hoverTarget(*t, a.Hover.Frac) {
			r.add(caseName, "操作", false, "hover 未命中目标："+targetDesc(t))
			return false
		}
		// 悬停弹浮层（Dropdown/Tooltip）额外轮询：hover 分发到 Child 的
		// Enter 若在高负载下晚一拍，浮层尚未 Show，随后 overlay 断言读 0。
		// 等浮层出现（最多 2s——全量末端高负载下 Enter 分发可能晚数拍），
		// 出现后留渲染余量。
		if r.c.Overlay() != nil {
			deadline := time.Now().Add(2 * time.Second)
			for overlayCountUI(r.c, "") == 0 && time.Now().Before(deadline) {
				time.Sleep(30 * time.Millisecond)
			}
			if overlayCountUI(r.c, "") > 0 {
				settleFrames(r.c, 300*time.Millisecond)
				time.Sleep(150 * time.Millisecond)
			}
		}
	case a.TypeText != "":
		typed := a.TypeText
		inject := func() {
			for _, ch := range typed {
				injectChar(r.c, ch)
				time.Sleep(15 * time.Millisecond)
			}
			// 键入后落帧等待：高负载下逐字符注入可能未全部落入编辑模型就
			// 进入下一步（form 提交读到空用户名→校验失败偶发实证）。
			settleFrames(r.c, 400*time.Millisecond)
		}
		// 自校验/补输（不硬失败）：键入目标候选=当前焦点控件（点击聚焦
		// 后键入；建议项/按钮点击后键入也回输入框）。掩码/只读/转换类
		// 输入合法地不出现原串，故本步只在"焦点文本完全未变化"（逐字符
		// 注入整体丢失，典型是聚焦晚落帧）时点焦点节点自身中心重聚焦并
		// 补输一次；真丢键仍由用例自身断言兜底（语义与旧固定等待一致，
		// 只是多了补输与轮询）。
		verifySink := func() (*scene.Node, bool) {
			if f := r.c.Focus(); f != nil {
				if cur := f.Current(); cur != nil && cur.Node != nil && nodeHasText(cur.Node) {
					return cur.Node, true
				}
			}
			return nil, false
		}
		sink, verifiable := verifySink()
		before := ""
		if verifiable {
			before = nodeTextAll(sink)
		}
		matched := func() bool {
			if !verifiable {
				return true
			}
			s, ok := verifySink()
			return ok && nodeTextContains(s, typed)
		}
		unchanged := func() bool {
			s, ok := verifySink()
			return ok && nodeTextAll(s) == before
		}
		poll := func(d time.Duration) {
			deadline := time.Now().Add(d)
			for !matched() && time.Now().Before(deadline) {
				time.Sleep(50 * time.Millisecond)
			}
		}
		inject()
		poll(1500 * time.Millisecond)
		if verifiable && !matched() && unchanged() {
			if s, ok := verifySink(); ok {
				p := s.BoundsInRoot().Center()
				injectClickBtn(r.c, p.X, p.Y, 1, input.ButtonLeft)
				settleFrames(r.c, 300*time.Millisecond)
				inject()
				poll(1500 * time.Millisecond)
			}
		}
	case a.Clear != nil:
		// 清空输入框：click 聚焦 → 校验焦点 → Ctrl+A/Delete。
		// 点击/焦点走 clickPointIntoView + 自校验：满屏目标的节点中心可能
		// 在视口外，或聚焦重建晚落帧；注入不到目标时键序列会静默丢给旧
		// 焦点。2026-12-11 carousel 轮门禁 textarea「Home 视口回行首」的
		// 一次性失败未能复现（该 case 目标为 140 高控件，归因未证实）；
		// 本自校验把“静默丢键”收敛为可重试 / 显式失败。
		if _, ok := r.locate(*a.Clear); !ok {
			r.add(caseName, "操作", false, "clear 目标不存在："+targetDesc(a.Clear))
			return false
		}
		if !r.clearTarget(*a.Clear) {
			r.add(caseName, "操作", false, "clear 未能聚焦目标："+targetDesc(a.Clear))
			return false
		}
		before := ""
		if n, ok := r.locate(*a.Clear); ok {
			before = nodeTextAll(n)
		}
		for attempt := 0; attempt < 2; attempt++ {
			r.sendClearKeys()
			after := ""
			if n, ok := r.locate(*a.Clear); ok {
				after = nodeTextAll(n)
			}
			if after != before {
				break // 文本已变化（目标本已为空时 before==after 属正常态）
			}
		}
	case a.Paste != nil:
		s := a.Paste.Text()
		if s == "" {
			r.add(caseName, "操作", false, "paste 文本为空")
			return false
		}
		injectPaste := func() {
			windows.NewClipboard().WriteText(s)
			time.Sleep(40 * time.Millisecond)
			r.c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: input.CodeV,
				Mods: input.ModControl, Time: time.Now()})
			time.Sleep(40 * time.Millisecond)
			r.c.PushEvent(&input.KeyEvent{Kind: input.KeyUp, Code: input.CodeV,
				Mods: input.ModControl, Time: time.Now()})
			settleFrames(r.c, 400*time.Millisecond)
		}
		// 自校验/补发（同 typeText 口径）：焦点控件子树应出现粘贴文本
		// 的尾段；整体未变化（平台丢输入/剪贴板被占）时重写剪贴板并
		// 重发一次。真丢粘贴仍由用例断言兜底，不在此硬失败。
		tail := []rune(s)
		if len(tail) > 8 {
			tail = tail[len(tail)-8:]
		}
		sinkText := func() (string, bool) {
			if f := r.c.Focus(); f != nil {
				if cur := f.Current(); cur != nil && cur.Node != nil && nodeHasText(cur.Node) {
					return nodeTextAll(cur.Node), true
				}
			}
			return "", false
		}
		before, verifiable := sinkText()
		injectPaste()
		pollUntil := func(d time.Duration) bool {
			deadline := time.Now().Add(d)
			for time.Now().Before(deadline) {
				if cur, ok := sinkText(); ok && strings.Contains(cur, string(tail)) {
					return true
				}
				time.Sleep(50 * time.Millisecond)
			}
			return false
		}
		if !pollUntil(1200*time.Millisecond) && verifiable {
			if cur, ok := sinkText(); ok && cur == before {
				injectPaste()
				pollUntil(1200 * time.Millisecond)
			}
		}
	case a.Key != "":
		code, ok := keyCodeOf(a.Key)
		if !ok {
			r.add(caseName, "操作", false, "未知键："+a.Key)
			return false
		}
		r.c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Code: code, Time: time.Now()})
		if a.Key == "enter" {
			// 真实平台 TranslateMessage 会把 Enter 变成 WM_CHAR '\r'
			// （多行换行走字符管线；单行会被编辑模型过滤）。
			time.Sleep(10 * time.Millisecond)
			r.c.PushEvent(&input.KeyEvent{Kind: input.KeyDown, Text: "\r", Time: time.Now()})
		}
		time.Sleep(20 * time.Millisecond)
	case a.Wheel != nil:
		if a.WheelAxis == "x" {
			// 横向滚轮（Delta.X）：可指定注入位置（TextArea 等内层滚动控件）。
			if a.WheelAt != nil {
				t := def
				if a.WheelAt.Target != nil {
					t = a.WheelAt.Target
				}
				if t == nil {
					r.add(caseName, "操作", false, "wheelAt 缺少目标")
					return false
				}
				p, ok := r.clickPointIntoView(*t, a.WheelAt.Frac)
				if !ok {
					r.add(caseName, "操作", false, "wheelAt 目标点不可达："+targetDesc(t))
					return false
				}
				injectWheelXAt(r.c, p.X, p.Y, *a.Wheel)
			} else {
				injectWheelXAt(r.c, 300, 300, *a.Wheel)
			}
		} else if a.WheelAt != nil {
			// 指定位置滚动：内层滚动控件（TextArea）要落在控件视口内，
			// 否则固定点可能落在页面背景上（滚的是页面）。
			t := def
			if a.WheelAt.Target != nil {
				t = a.WheelAt.Target
			}
			if t == nil {
				r.add(caseName, "操作", false, "wheelAt 缺少目标")
				return false
			}
			p, ok := r.clickPointIntoView(*t, a.WheelAt.Frac)
			if !ok {
				r.add(caseName, "操作", false, "wheelAt 目标点不可达："+targetDesc(t))
				return false
			}
			injectWheelAt(r.c, p.X, p.Y, *a.Wheel)
		} else {
			injectWheel(r.c, 1035, 400, *a.Wheel)
		}
	case a.MoveOut:
		injectLeave(r.c)
	case a.Wait > 0:
		time.Sleep(time.Duration(a.Wait) * time.Millisecond)
	default:
		r.add(caseName, "操作", false, "空操作")
		return false
	}
	time.Sleep(150 * time.Millisecond)
	return true
}

func keyCodeOf(name string) (input.KeyCode, bool) {
	switch name {
	case "escape":
		return input.CodeEscape, true
	case "enter":
		return input.CodeEnter, true
	case "tab":
		return input.CodeTab, true
	case "space":
		return input.CodeSpace, true
	case "backspace":
		return input.CodeBackspace, true
	case "delete":
		return input.CodeDelete, true
	case "left":
		return input.CodeLeft, true
	case "right":
		return input.CodeRight, true
	case "up":
		return input.CodeUp, true
	case "down":
		return input.CodeDown, true
	case "home":
		return input.CodeHome, true
	case "end":
		return input.CodeEnd, true
	case "pageup":
		return input.CodePageUp, true
	case "pagedown":
		return input.CodePageDown, true
	}
	return input.CodeUnknown, false
}

// ── 断言 ────────────────────────────────────────────────────────────

func (r *specRunner) doAssert(caseName string, def *SpecTarget, as SpecAssertion) {
	target := as.Target
	if target == nil && as.Of != nil {
		target = as.Of
	}
	if target == nil {
		target = def
	}
	switch as.Kind {
	case "exists":
		need := as.Count
		if need <= 0 {
			need = 1
		}
		got := r.countNodes(*target)
		// 期望"存在"时轮询等待：高负载下浮层/选项的 Show 可能晚于固定
		// sleep（mentions 候选面板偶发"×0 ≥ 1"实证）。只对存在方向轮询，
		// absent 不等待（那会掩盖真的没删掉）。
		if got < need {
			deadline := time.Now().Add(1500 * time.Millisecond)
			for got < need && time.Now().Before(deadline) {
				settleFrames(r.c, 200*time.Millisecond)
				time.Sleep(60 * time.Millisecond)
				got = r.countNodes(*target)
			}
		}
		r.add(caseName, "exists", got >= need, fmt.Sprintf("%s ×%d ≥ %d", targetDesc(target), got, need))
	case "absent":
		got := r.countNodes(*target)
		// 轮询到目标消失（与 colorDelta 同口径）：高负载下触发 absent 的
		// 重建（过滤/卸载）可能晚于固定 sleep 落帧（autocomplete 过滤组
		// 偶发仍在的实证）；只对"期望消失"方向轮询，不掩盖真实残留。
		deadline := time.Now().Add(1500 * time.Millisecond)
		for got > 0 && time.Now().Before(deadline) {
			settleFrames(r.c, 200*time.Millisecond)
			time.Sleep(60 * time.Millisecond)
			got = r.countNodes(*target)
		}
		r.add(caseName, "absent", got == 0, fmt.Sprintf("%s ×%d", targetDesc(target), got))
	case "geometry":
		r.assertGeometry(caseName, target, as)
	case "color":
		expect, note, ok := parseExpectedColor(as.Expect)
		if !ok {
			r.add(caseName, "color", false, "无法解析 expect")
			return
		}
		tol := 10.0
		if as.Tol != nil {
			tol = *as.Tol
		}
		img := grab(r.c)
		rect := r.sampleRect(target, as.Frac)
		avg := r.sampleInk(img, target, rect)
		want := [3]float64{float64(expect.R), float64(expect.G), float64(expect.B)}
		pass := abs3Diff(avg, want) <= tol
		r.add(caseName, "color", pass,
			fmt.Sprintf("%s 实测 %s 期望 %s(%s) Δ≤%.0f", targetDesc(target), fmtHex(avg), fmtHex(want), note, tol))
	case "colorDelta":
		minRatio := 0.02
		if as.MinRatio != nil {
			minRatio = *as.MinRatio
		}
		// tolPeak 控制通道阈值：hover 底色变化只有几个色阶（#FFF→#FAFAFA），
		// 用默认 12 会漏检，需要 3。
		thresh := uint8(12)
		if as.TolPeak != nil {
			thresh = uint8(*as.TolPeak)
		}
		img := grab(r.c)
		rect := r.sampleRect(target, as.Frac)
		ratio := regionChangedThresh(r.start, img, r.pxr(rect), thresh)
		// 高负载串行回归下，hover/交互触发的重建可能晚于固定 sleep 落帧，
		// 抓到的仍是基线帧（delta=0.000 偶发实证）。不足时轮询多等几帧
		//（最多 1.5s），不削弱断言——只是给异步重建落帧留时间。
		deadline := time.Now().Add(1500 * time.Millisecond)
		for ratio < minRatio && time.Now().Before(deadline) {
			settleFrames(r.c, 200*time.Millisecond)
			time.Sleep(80 * time.Millisecond)
			img = grab(r.c)
			ratio = regionChangedThresh(r.start, img, r.pxr(rect), thresh)
		}
		r.add(caseName, "colorDelta", ratio >= minRatio,
			fmt.Sprintf("%s 变化 %.3f ≥ %.3f（阈值 %d）", targetDesc(target), ratio, minRatio, thresh))
	case "focus":
		label := "nil"
		if d := r.c.Dispatcher(); d != nil {
			if fn := d.Focus(); fn != nil {
				label = fn.HitSpec().Label
			}
		}
		want := ""
		if target != nil {
			want = target.Label
		}
		pass := label == want
		r.add(caseName, "focus", pass, fmt.Sprintf("焦点 %s == %s", label, want))
	case "overlay":
		got := r.overlayCount(as.Band)
		// 期望有浮层时轮询等待（高负载下浮层 Show 可能晚于固定 sleep；
		// datepicker 时间联动偶发"浮层 0 期望 1"实证）。只对"期望存在"
		// 方向轮询——期望关闭时不应等待（那会掩盖真的关不掉）。
		if as.Count > 0 && got < as.Count {
			deadline := time.Now().Add(1500 * time.Millisecond)
			for got < as.Count && time.Now().Before(deadline) {
				settleFrames(r.c, 200*time.Millisecond)
				time.Sleep(60 * time.Millisecond)
				got = r.overlayCount(as.Band)
			}
		}
		pass := got >= as.Count
		if as.Count == 0 {
			pass = got == 0
		}
		r.add(caseName, "overlay", pass, fmt.Sprintf("%s 浮层 %d（期望 %d）", as.Band, got, as.Count))
	case "scroll":
		got := r.scrollOffset() - r.startOff
		pass := true
		detail := fmt.Sprintf("滚动偏移变化 %.0f", got)
		if as.MinDelta != nil {
			if *as.MinDelta >= 0 {
				pass = got >= *as.MinDelta
			} else {
				pass = got <= *as.MinDelta
			}
			detail = fmt.Sprintf("滚动偏移变化 %.0f，期望 <=%.0f", got, *as.MinDelta)
		}
		r.add(caseName, "scroll", pass, detail)
	case "innerScroll":
		n, ok := r.locate(*target)
		if !ok {
			r.add(caseName, "innerScroll", false, "目标不存在："+targetDesc(target))
			return
		}
		got := r.nodeScrollOffset(n) - r.startInner
		pass := true
		detail := fmt.Sprintf("内层滚动偏移变化 %.0f", got)
		if as.MinDelta != nil {
			if *as.MinDelta >= 0 {
				pass = got >= *as.MinDelta
			} else {
				pass = got <= *as.MinDelta
			}
			detail = fmt.Sprintf("内层滚动偏移变化 %.0f，期望 >=%.0f", got, *as.MinDelta)
		}
		r.add(caseName, "innerScroll", pass, detail)
	case "borderWidth":
		img := grab(r.c)
		rect := r.sampleRect(target, as.Frac)
		// 像素宽度换算回 DIP（S≠1 时物理边框厚 = DIP×S；断言口径保持 DIP）。
		raw := borderWidthOf(img, r.pxr(rect))
		got := int(float64(raw)/float64(r.pxNow()) + 0.5)
		tol := 1
		if as.Tol != nil {
			tol = int(*as.Tol)
		}
		pass := got >= as.ExpectWidth-tol && got <= as.ExpectWidth+tol
		r.add(caseName, "borderWidth", pass,
			fmt.Sprintf("%s 边框 %dpx（期望 %d±%d）", targetDesc(target), got, as.ExpectWidth, tol))
	case "borderColor":
		img := grab(r.c)
		at := target
		if as.Target != nil {
			at = as.Target // 断言级覆盖：交互目标与采样目标不同（hover 打在行上、采盒子）
		}
		rect := r.sampleRect(at, as.Frac)
		expect, note, ok := parseExpectedColor(as.Expect)
		if !ok {
			r.add(caseName, "borderColor", false, "无法解析 expect")
			return
		}
		tol := 24.0
		if as.Tol != nil {
			tol = *as.Tol
		}
		got, found := borderColorOf(img, r.pxr(rect))
		// frac 带采样对 1px 边框不可靠：边框行随设备像素对齐落在带内不同
		// 行，整数截断还会把 crisp 行裁掉。扫描线找"与内部参考色差异最大
		// 的行"=边框行（光晕/阴影行差异小），取该行横向前 10%..90% 均色。
		want := [3]float64{float64(expect.R), float64(expect.G), float64(expect.B)}
		// 高负载下 hover 边框转色可能晚落帧（读到 hover 前的旧色偶发实证）。
		// 不符时轮询多等几帧（最多 2.5s），不削弱断言。
		deadline := time.Now().Add(2500 * time.Millisecond)
		for (!found || abs3Diff(got, want) > tol) && time.Now().Before(deadline) {
			settleFrames(r.c, 200*time.Millisecond)
			time.Sleep(80 * time.Millisecond)
			img = grab(r.c)
			got, found = borderColorOf(img, r.pxr(rect))
		}
		pass := found && abs3Diff(got, want) <= tol
		r.add(caseName, "borderColor", pass,
			fmt.Sprintf("%s@rect(%.1f,%.1f %.1fx%.1f) 边框行色 ≈ %s（实测 %s Δ%.0f ≤ %.0f）", targetDesc(target),
				rect.Min.X, rect.Min.Y, rect.W(), rect.H(), note, fmtHex(got),
				abs3Diff(got, want), tol))
	case "centeredIn":
		a, ok := r.locate(*target)
		if !ok {
			r.add(caseName, "centeredIn", false, "被测元素不存在："+targetDesc(target))
			return
		}
		if as.Ref == nil {
			r.add(caseName, "centeredIn", false, "缺少 ref 参照")
			return
		}
		b, ok := r.locate(*as.Ref)
		if !ok {
			r.add(caseName, "centeredIn", false, "参照元素不存在："+targetDesc(as.Ref))
			return
		}
		ba, bb := a.BoundsInRoot(), b.BoundsInRoot()
		tol := float32(2)
		if as.Tol != nil {
			tol = float32(*as.Tol)
		}
		dy := ba.Center().Y - bb.Center().Y
		if dy < 0 {
			dy = -dy
		}
		insideX := ba.Min.X >= bb.Min.X-1 && ba.Max.X <= bb.Max.X+1
		pass := dy <= tol && insideX
		r.add(caseName, "centeredIn", pass,
			fmt.Sprintf("%s 垂直中心差 %.1f ≤ %.1f 且水平在 %s 内=%v",
				targetDesc(target), dy, tol, targetDesc(as.Ref), insideX))
	case "sideIn":
		a, ok := r.locate(*target)
		if !ok || as.Ref == nil {
			r.add(caseName, "sideIn", false, "被测/参照元素缺失")
			return
		}
		bb, ok := r.locate(*as.Ref)
		if !ok {
			r.add(caseName, "sideIn", false, "参照元素不存在："+targetDesc(as.Ref))
			return
		}
		ax := a.BoundsInRoot().Center().X
		bx := bb.BoundsInRoot().Center().X
		pass := (as.Side == "right" && ax > bx) || (as.Side == "left" && ax < bx)
		r.add(caseName, "sideIn", pass,
			fmt.Sprintf("%s 中心 x=%.0f，%s %s 中心 x=%.0f", targetDesc(target), ax,
				as.Side, targetDesc(as.Ref), bx))
	case "vAlign":
		a, ok := r.locate(*target)
		if !ok || as.Ref == nil {
			r.add(caseName, "vAlign", false, "被测/参照元素缺失")
			return
		}
		bb, ok := r.locate(*as.Ref)
		if !ok {
			r.add(caseName, "vAlign", false, "参照元素不存在："+targetDesc(as.Ref))
			return
		}
		dy := a.BoundsInRoot().Center().Y - bb.BoundsInRoot().Center().Y
		if dy < 0 {
			dy = -dy
		}
		tol := float32(2)
		if as.Tol != nil {
			tol = float32(*as.Tol)
		}
		r.add(caseName, "vAlign", dy <= tol,
			fmt.Sprintf("%s 与 %s 垂直中心差 %.1f ≤ %.1f", targetDesc(target), targetDesc(as.Ref), dy, tol))
	case "gapBetween":
		a, ok := r.locate(*target)
		if !ok || as.Ref == nil {
			r.add(caseName, "gapBetween", false, "被测/参照元素缺失")
			return
		}
		bb, ok := r.locate(*as.Ref)
		if !ok {
			r.add(caseName, "gapBetween", false, "参照元素不存在："+targetDesc(as.Ref))
			return
		}
		ba, bbb := a.BoundsInRoot(), bb.BoundsInRoot()
		gap := bbb.Min.X - ba.Max.X // 被测在左
		if gap < 0 {
			gap = ba.Min.X - bbb.Max.X // 被测在右
		}
		want := 8.0
		if as.GapExpect != nil {
			want = *as.GapExpect
		}
		tol := 1.5
		if as.Tol != nil {
			tol = *as.Tol
		}
		d := float64(gap) - want
		if d < 0 {
			d = -d
		}
		r.add(caseName, "gapBetween", d <= tol,
			fmt.Sprintf("%s 与 %s 间距 %.1f（期望 %.1f±%.1f）", targetDesc(target), targetDesc(as.Ref), gap, want, tol))
	case "colorRatio":
		expect, note, ok := parseExpectedColor(as.Expect)
		if !ok {
			r.add(caseName, "colorRatio", false, "无法解析 expect")
			return
		}
		minRatio := 0.05
		if as.MinRatio != nil {
			minRatio = *as.MinRatio
		}
		tol := 24.0
		if as.Tol != nil {
			tol = *as.Tol
		}
		at := target
		if as.Target != nil {
			at = as.Target // 断言级覆盖：case 锚保证可见性、采样打别的节点
		}
		img := grab(r.c)
		rect := r.sampleRect(at, as.Frac)
		ratio := colorRatioOf(img, r.pxr(rect), expect, tol)
		// 不足时轮询多等几帧（最多 1.5s）：hover 触发的转色重建在高负载下
		// 可能晚于固定 sleep（button hover 文字转主色偶发 0.010 实证）。
		// 只在不足方向等待，不削弱阈值。
		//
		// 每轮重新定位取 rect：ensureVisible 的滚动动画在 case 开始后仍可能
		// 继续，复用首拍矩形会永远采在旧位置（滚动深处头像偶发 0.167
		// 实证——采样矩形整体偏出目标）。
		deadline := time.Now().Add(1500 * time.Millisecond)
		for ratio < minRatio && time.Now().Before(deadline) {
			settleFrames(r.c, 200*time.Millisecond)
			time.Sleep(80 * time.Millisecond)
			img = grab(r.c)
			rect = r.sampleRect(at, as.Frac)
			ratio = colorRatioOf(img, r.pxr(rect), expect, tol)
		}
		r.add(caseName, "colorRatio", ratio >= minRatio,
			fmt.Sprintf("%s %s 占比 %.3f ≥ %.3f", targetDesc(target), note, ratio, minRatio))
	case "text":
		n, ok := r.locate(*target)
		if !ok && !r.caseBounds.IsEmpty() {
			// 点击后文案变了，文本锚失效：按初始位置就近匹配同 label 节点。
			n, ok = r.locateNear(*target, r.caseBounds.Center())
		}
		contains := ok && nodeTextContains(n, as.Text)
		// 期望"包含"时轮询等待：键入/点选后的文本回写可能晚于固定 sleep
		//（@@↓Enter 偶发"文本未包含 @antd"实证）。反向断言不等待。
		if !contains && !as.NotContains {
			deadline := time.Now().Add(1500 * time.Millisecond)
			for !contains && time.Now().Before(deadline) {
				settleFrames(r.c, 200*time.Millisecond)
				time.Sleep(60 * time.Millisecond)
				n, ok = r.locate(*target)
				if !ok && !r.caseBounds.IsEmpty() {
					n, ok = r.locateNear(*target, r.caseBounds.Center())
				}
				contains = ok && nodeTextContains(n, as.Text)
			}
		}
		if as.NotContains {
			// 反向断言：子树必须**不含**该文本（折叠收起后内容节点不存在）。
			// 节点定位不到本身就含"内容缺失"的语义（内容已随收起消失），
			// 不算定位错误——ensureVisible 已在采样前跑过。
			// 键入替换等异步链路在高负载下可能晚于固定等待：轮询到"确实
			// 不含"或超时（不削弱断言，最终状态仍须满足）。
			if contains {
				deadline := time.Now().Add(1500 * time.Millisecond)
				for contains && time.Now().Before(deadline) {
					settleFrames(r.c, 200*time.Millisecond)
					time.Sleep(60 * time.Millisecond)
					n, ok = r.locate(*target)
					if !ok && !r.caseBounds.IsEmpty() {
						n, ok = r.locateNear(*target, r.caseBounds.Center())
					}
					contains = ok && nodeTextContains(n, as.Text)
				}
			}
			pass := !contains
			detail := fmt.Sprintf("文本不含：%s", as.Text)
			if contains {
				detail = fmt.Sprintf("文本仍包含：%s", as.Text)
			}
			r.add(caseName, "text", pass, fmt.Sprintf("%s %s", targetDesc(target), detail))
			return
		}
		pass := contains
		detail := "文本未包含：" + as.Text
		if !ok {
			detail += "（目标不存在）"
		} else if !pass {
			detail += "（实际：" + truncText(nodeTextAll(n), 120) + "）"
		}
		if pass {
			detail = "文本包含：" + as.Text
		}
		r.add(caseName, "text", pass, fmt.Sprintf("%s %s", targetDesc(target), detail))
	case "template":
		r.runTemplate(caseName, def, as)
	default:
		r.add(caseName, "断言", false, "未知 kind："+as.Kind)
	}
}

func (r *specRunner) assertGeometry(caseName string, target *SpecTarget, as SpecAssertion) {
	n, ok := r.locate(*target)
	if !ok {
		r.add(caseName, "geometry", false, "目标不存在："+targetDesc(target))
		return
	}
	b := n.BoundsInRoot()
	vh := r.c.Scene().Size().H
	checks := []struct {
		ok     bool
		detail string
	}{}
	if as.RightOf != nil {
		if o, ok2 := r.locate(*as.RightOf); ok2 {
			ob := o.BoundsInRoot()
			checks = append(checks, struct {
				ok     bool
				detail string
			}{b.Min.X >= ob.Max.X, fmt.Sprintf("x %.0f ≥ 右邻右缘 %.0f", b.Min.X, ob.Max.X)})
		}
	}
	if as.Below != nil {
		if o, ok2 := r.locate(*as.Below); ok2 {
			ob := o.BoundsInRoot()
			checks = append(checks, struct {
				ok     bool
				detail string
			}{b.Min.Y >= ob.Max.Y-1, fmt.Sprintf("y %.0f ≥ 上邻底缘 %.0f", b.Min.Y, ob.Max.Y)})
		}
	}
	if len(as.XBetween) == 2 {
		x := b.Min.X
		checks = append(checks, struct {
			ok     bool
			detail string
		}{x >= as.XBetween[0] && x <= as.XBetween[1],
			fmt.Sprintf("x %.0f ∈ [%.0f,%.0f]", x, as.XBetween[0], as.XBetween[1])})
	}
	if as.WidthAtLeast > 0 {
		checks = append(checks, struct {
			ok     bool
			detail string
		}{b.W() >= as.WidthAtLeast, fmt.Sprintf("宽 %.0f ≥ %.0f", b.W(), as.WidthAtLeast)})
	}
	if as.HeightAtLeast > 0 {
		checks = append(checks, struct {
			ok     bool
			detail string
		}{b.H() >= as.HeightAtLeast, fmt.Sprintf("高 %.0f ≥ %.0f", b.H(), as.HeightAtLeast)})
	}
	if len(as.WidthBetween) == 2 {
		checks = append(checks, struct {
			ok     bool
			detail string
		}{b.W() >= as.WidthBetween[0] && b.W() <= as.WidthBetween[1],
			fmt.Sprintf("宽 %.0f ∈ [%.0f,%.0f]", b.W(), as.WidthBetween[0], as.WidthBetween[1])})
	}
	if len(as.HeightBetween) == 2 {
		checks = append(checks, struct {
			ok     bool
			detail string
		}{b.H() >= as.HeightBetween[0] && b.H() <= as.HeightBetween[1],
			fmt.Sprintf("高 %.0f ∈ [%.0f,%.0f]", b.H(), as.HeightBetween[0], as.HeightBetween[1])})
	}
	if len(as.CenterYWithin) == 2 {
		cy := (b.Min.Y + b.Max.Y) / 2
		checks = append(checks, struct {
			ok     bool
			detail string
		}{cy >= as.CenterYWithin[0] && cy <= as.CenterYWithin[1],
			fmt.Sprintf("中心 y %.0f ∈ [%.0f,%.0f]", cy, as.CenterYWithin[0], as.CenterYWithin[1])})
	}
	if as.InViewport {
		checks = append(checks, struct {
			ok     bool
			detail string
		}{b.Max.Y > 0 && b.Min.Y < vh, fmt.Sprintf("bounds %v 在视口 [0,%.0f]", b, vh)})
	}
	tol := float64(1)
	if as.Tol != nil {
		tol = *as.Tol
	}
	if as.YAnchor != nil {
		if o, ok2 := r.locate(*as.YAnchor); ok2 {
			ob := o.BoundsInRoot()
			want := ob.Min.Y + float32(as.YDelta)
			d := float64(b.Min.Y - want)
			if d < 0 {
				d = -d
			}
			checks = append(checks, struct {
				ok     bool
				detail string
			}{d <= tol, fmt.Sprintf("顶边 y %.0f ≈ 锚顶 %.0f+%.0f (Δ%.1f)", b.Min.Y, ob.Min.Y, as.YDelta, d)})
		}
	}
	if as.YBottomAnchor != nil {
		if o, ok2 := r.locate(*as.YBottomAnchor); ok2 {
			ob := o.BoundsInRoot()
			want := ob.Max.Y - float32(as.YDelta)
			d := float64(b.Min.Y - want)
			if d < 0 {
				d = -d
			}
			checks = append(checks, struct {
				ok     bool
				detail string
			}{d <= tol, fmt.Sprintf("顶边 y %.0f ≈ 锚底 %.0f-%.0f (Δ%.1f)", b.Min.Y, ob.Max.Y, as.YDelta, d)})
		}
	}
	if as.XAnchor != nil {
		if o, ok2 := r.locate(*as.XAnchor); ok2 {
			ob := o.BoundsInRoot()
			want := ob.Min.X + float32(as.XDelta)
			d := float64(b.Min.X - want)
			if d < 0 {
				d = -d
			}
			checks = append(checks, struct {
				ok     bool
				detail string
			}{d <= tol, fmt.Sprintf("左边 x %.0f ≈ 锚左 %.0f+%.0f (Δ%.1f)", b.Min.X, ob.Min.X, as.XDelta, d)})
		}
	}
	if len(checks) == 0 {
		r.add(caseName, "geometry", false, "geometry 无可判定项")
		return
	}
	for _, c := range checks {
		r.add(caseName, "geometry", c.ok, c.detail)
	}
}

// ── 交互模板（§5）──────────────────────────────────────────────────

func (r *specRunner) runTemplate(caseName string, def *SpecTarget, as SpecAssertion) {
	if def == nil {
		r.add(caseName, "template:"+as.Template, false, "模板缺少 target")
		return
	}
	switch as.Template {
	case "toggle":
		r.tplToggle(caseName, *def)
	case "disabled-no-op":
		r.tplDisabledNoOp(caseName, *def, as)
	case "input-focus":
		r.tplInputFocus(caseName, *def)
	case "input-type":
		r.tplInputType(caseName, *def)
	case "autocomplete-select":
		r.tplAutocompleteSelect(caseName, *def, as)
	case "tooltip-dark":
		r.tplTooltipDark(caseName, *def)
	case "table-row-select":
		r.tplTableRowSelect(caseName, *def)
	case "select-open-close":
		r.tplSelectOpenClose(caseName, *def)
	case "slider-jump":
		r.tplSliderJump(caseName, *def)
	case "rate-set":
		r.tplRateSet(caseName, *def)
	case "segment-select":
		r.tplSegmentSelect(caseName, *def)
	case "tree-node-select":
		r.tplTreeNodeSelect(caseName, *def)
	case "collapse-toggle":
		r.tplCollapseToggle(caseName, *def)
	case "button-press":
		r.tplButtonPress(caseName, *def)
	case "wave-ripple":
		r.tplWaveRipple(caseName, *def)
	case "spinner-spin":
		r.tplSpinnerSpin(caseName, *def, as)
	case "animate":
		r.tplAnimate(caseName, *def, as)
	default:
		r.add(caseName, "template:"+as.Template, false, "未实现的模板")
	}
}

// tplWaveRipple 验证点击出现 antd Wave 光晕：点击后在目标下缘外 6px 环带
// 密采样（~900ms 窗口），任意一帧变色 ≥1% 即通过。
//
// 必须模板内自采样：runCase 在 then 前有固定的 400+400ms 落帧等待，而
// 波纹寿命 1.2s——用普通 colorDelta 断言会与寿命赛跑（真窗实测 0.000）。
func (r *specRunner) tplWaveRipple(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:wave-ripple", false, "目标不存在")
		return
	}
	// 清 hover 残留，拿稳定基线。
	injectLeave(r.c)
	settleFrames(r.c, 100*time.Millisecond)
	if n2, ok2 := r.locate(t); ok2 {
		n = n2
	}
	rect := n.BoundsInRoot()
	p := clickPoint(rect, nil)
	before := grab(r.c)
	// 环带：下缘外 1..7px，横向避开圆角。
	band := geom.Rect{
		Min: geom.Pt(rect.Min.X+rect.W()*0.15, rect.Max.Y+1),
		Max: geom.Pt(rect.Max.X-rect.W()*0.15, rect.Max.Y+7),
	}
	injectDown(r.c, p.X, p.Y)
	time.Sleep(40 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	best := 0.0
	deadline := time.Now().Add(900 * time.Millisecond)
	for time.Now().Before(deadline) {
		settleFrames(r.c, 60*time.Millisecond)
		img := grab(r.c)
		if ratio := regionChangedThresh(before, img, r.pxr(band), 3); ratio > best {
			best = ratio
			if best >= 0.01 {
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	r.add(caseName, "template:wave-ripple", best >= 0.01,
		fmt.Sprintf("波纹环带最大变化 %.3f ≥ 0.010", best))
}

// tplToggle：切换后视觉变化，再点同一位置切回后画面复原（验证 toggle 语义）。
// 第二次点击用首次的位置：文案开关切换后文本变了（"启用"→"停用"），
// 按文本重新定位会失败，但位置是稳定的。
func (r *specRunner) tplToggle(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:toggle", false, "目标不存在")
		return
	}
	rect := n.BoundsInRoot()
	before := grab(r.c)
	avgBefore := sampleRect(before, r.pxr(rect))

	p := clickPoint(rect, nil)
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	time.Sleep(280 * time.Millisecond)
	mid := grab(r.c)
	ratio := regionChanged(before, mid, r.pxr(rect))
	r.add(caseName, "template:toggle", ratio >= 0.02,
		fmt.Sprintf("切换变化 %.3f ≥ 0.020", ratio))

	// 再点一次：状态回到原样。指针先移出再比：悬停态会让"复原"差出色差。
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	injectLeave(r.c)
	time.Sleep(300 * time.Millisecond)
	back := grab(r.c)
	avgBack := sampleRect(back, r.pxr(rect))
	pass := abs3Diff(avgBefore, avgBack) <= 12
	r.add(caseName, "template:toggle", pass,
		fmt.Sprintf("往返复原 Δ=%.1f ≤ 12", abs3Diff(avgBefore, avgBack)))
}

// tplDisabledNoOp：禁区点击前后无任何变化（反向断言）。
// tplDisabledNoOp：点击后目标区域零变化（禁用/加载吞点击）。
// 自驱动动画控件（loading 旋钮/波纹）用 of 指定动画子树：其矩形（外扩
// 1px 覆盖 AA 出血）从比较中排除——断言语义仍是"除动画外整件零变化"。
func (r *specRunner) tplDisabledNoOp(caseName string, t SpecTarget, as SpecAssertion) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:disabled-no-op", false, "目标不存在")
		return
	}
	rect := n.BoundsInRoot()
	var excl geom.Rect
	if as.Of != nil {
		var anim *scene.Node
		n.Walk(func(x *scene.Node) bool {
			if anim == nil && x.HitSpec().Label == as.Of.Label {
				anim = x
			}
			return anim == nil
		})
		if anim != nil {
			excl = anim.BoundsInRoot().Expand(1)
		}
	}
	before := grab(r.c)
	p := clickPoint(rect, nil)
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	time.Sleep(280 * time.Millisecond)
	after := grab(r.c)
	region := regionChangedThreshExcl(before, after, r.pxr(rect), 3, r.pxr(excl))
	frame := frameChanged(before, after)
	// 主判据=目标区域零变化；全帧阈值 0.002 容纳滚动条 thumb/页面级微噪
	//（带滚动条的页面整帧 3px 步进采样会扫到非零差异，实测 0.0015）。
	pass := region == 0 && frame < 0.002
	r.add(caseName, "template:disabled-no-op", pass,
		fmt.Sprintf("区域变化 %.3f==0 全帧 %.4f<0.002", region, frame))
}

// tplInputFocus：点击后焦点归属该输入框（失败时重定位重试，防高负载点空）。
func (r *specRunner) tplInputFocus(caseName string, t SpecTarget) bool {
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			settleFrames(r.c, 200*time.Millisecond)
		}
		p, ok := r.clickPointIntoView(t, nil)
		if !ok {
			continue
		}
		injectDown(r.c, p.X, p.Y)
		time.Sleep(60 * time.Millisecond)
		injectUp(r.c, p.X, p.Y)
		time.Sleep(200 * time.Millisecond)
		if r.focusWithin(t) {
			r.add(caseName, "template:input-focus", true,
				fmt.Sprintf("焦点 %s == %s", t.Label, t.Label))
			return true
		}
	}
	label := "nil"
	if d := r.c.Dispatcher(); d != nil {
		if fn := d.Focus(); fn != nil {
			label = fn.HitSpec().Label
		}
	}
	r.add(caseName, "template:input-focus", false,
		fmt.Sprintf("焦点 %s == %s", label, t.Label))
	return false
}

// tplInputType：聚焦后键入，文本出现在输入框内（未落地时重聚焦补输一次）。
func (r *specRunner) tplInputType(caseName string, t SpecTarget) {
	_ = r.tplInputFocus(caseName, t)
	typeOnce := func() bool {
		for _, ch := range "wg" {
			injectChar(r.c, ch)
			time.Sleep(20 * time.Millisecond)
		}
		deadline := time.Now().Add(2 * time.Second)
		for {
			if n, ok := r.locate(t); ok && nodeTextContains(n, "wg") {
				return true
			}
			if time.Now().After(deadline) {
				return false
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	pass := typeOnce()
	if !pass {
		// 聚焦晚落帧/首击点空：重聚焦后补输（真丢键仍由最终断言报失败）。
		_ = r.tplInputFocus(caseName, t)
		pass = typeOnce()
	}
	r.add(caseName, "template:input-type", pass, "输入框文本包含 wg")
}

// tplTableRowSelect：点击行后行背景 ≈ token Selection。
func (r *specRunner) tplTableRowSelect(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:table-row-select", false, "目标不存在")
		return
	}
	p := clickPoint(n.BoundsInRoot(), nil)
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	time.Sleep(300 * time.Millisecond)
	n2, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:table-row-select", false, "重建后目标不存在")
		return
	}
	// 采样行顶部条带避开行内文字（文字垂直居中；纯背景才可比 token）。
	// 高负载下点击到选中重绘可能晚于固定等待：轮询到期望色或超时
	// （不削弱断言，最终状态仍须达标；门禁尾载偶发读到 hover 底色实证）。
	want, ok := tokenColor("Selection")
	tol := 18.0
	rect := []float32{0.10, 0.05, 0.80, 0.12}
	avg := sampleRect(grab(r.c), r.pxr(nodeSampleRect(n2, rect)))
	pass := ok && abs3Diff(avg, [3]float64{float64(want.R), float64(want.G), float64(want.B)}) <= tol
	deadline := time.Now().Add(1500 * time.Millisecond)
	for !pass && time.Now().Before(deadline) {
		settleFrames(r.c, 200*time.Millisecond)
		time.Sleep(80 * time.Millisecond)
		if nx, okX := r.locate(t); okX {
			avg = sampleRect(grab(r.c), r.pxr(nodeSampleRect(nx, rect)))
			pass = ok && abs3Diff(avg, [3]float64{float64(want.R), float64(want.G), float64(want.B)}) <= tol
		}
	}
	r.add(caseName, "template:table-row-select", pass,
		fmt.Sprintf("行背景 %s ≈ token Selection", fmtHex(avg)))
}

// tplSelectOpenClose：点击开浮层、Esc 关、再次点击能重新打开（覆盖句柄复位）。
func (r *specRunner) tplSelectOpenClose(caseName string, t SpecTarget) {
	base := r.overlayCount("")
	// 轮询等待目标态而不是固定 sleep：机器负载高时帧泵延迟会让固定
	// 300ms 读到过期的浮层计数（全量门禁偶发 0→0 实证）。
	waitCount := func(want int) int {
		deadline := time.Now().Add(2 * time.Second)
		for {
			got := r.overlayCount("")
			if got == want || time.Now().After(deadline) {
				return got
			}
			time.Sleep(30 * time.Millisecond)
		}
	}
	open := func() int {
		n, ok := r.locate(t)
		if !ok {
			return -1
		}
		p := clickPoint(n.BoundsInRoot(), nil)
		injectDown(r.c, p.X, p.Y)
		injectUp(r.c, p.X, p.Y)
		return waitCount(base + 1)
	}
	afterOpen := open()
	r.add(caseName, "template:select-open-close", afterOpen == base+1,
		fmt.Sprintf("点击后浮层 %d → %d", base, afterOpen))
	injectEsc(r.c)
	afterEsc := waitCount(base)
	r.add(caseName, "template:select-open-close", afterEsc == base,
		fmt.Sprintf("Esc 后浮层 %d → %d", afterOpen, afterEsc))
	afterReopen := open()
	r.add(caseName, "template:select-open-close", afterReopen == base+1,
		fmt.Sprintf("再次点击浮层 → %d（句柄复位）", afterReopen))
	injectEsc(r.c)
	time.Sleep(150 * time.Millisecond)
}

// tplTooltipDark：悬停触发元素后，弹层（BandTooltip）应为深色底
// （antd colorBgSpotlight）——在锚点周边 ±160px 区域统计深色像素占比。
func (r *specRunner) tplTooltipDark(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:tooltip-dark", false, "目标不存在")
		return
	}
	b := n.BoundsInRoot()
	p := clickPoint(b, nil)
	hoverAt(r.c, p.X, p.Y)
	// 高负载下 hover 的 Enter 分发与浮层 Show 可能晚于固定 sleep：等落帧 +
	// 轮询浮层出现（最多 2s，与 hover 动作同口径），出现后留渲染余量。
	settleFrames(r.c, 600*time.Millisecond)
	if r.c.Overlay() != nil {
		deadline := time.Now().Add(2 * time.Second)
		for overlayCountUI(r.c, "") == 0 && time.Now().Before(deadline) {
			time.Sleep(30 * time.Millisecond)
		}
	}
	time.Sleep(250 * time.Millisecond)
	// 弹层横向不超出锚点太多（默认 Top 居中/Bottom）：只统计锚点正上
	// 40px + 正下 40px 两条带（弹层必然落在其中之一），避免大面积白底
	// 页面稀释占比。
	above := geom.RectXYWH(b.Min.X, b.Min.Y-40, b.W(), 40)
	below := geom.RectXYWH(b.Min.X, b.Max.Y, b.W(), 40)
	ratioOf := func() float64 {
		img := grab(r.c)
		dark, total := 0, 0
		for _, region := range []geom.Rect{r.pxr(above), r.pxr(below)} {
			x0, y0 := int(region.Min.X), int(region.Min.Y)
			x1, y1 := int(region.Max.X), int(region.Max.Y)
			bounds := img.Bounds()
			if x0 < bounds.Min.X {
				x0 = bounds.Min.X
			}
			if y0 < bounds.Min.Y {
				y0 = bounds.Min.Y
			}
			if x1 > bounds.Max.X {
				x1 = bounds.Max.X
			}
			if y1 > bounds.Max.Y {
				y1 = bounds.Max.Y
			}
			for y := y0; y < y1; y++ {
				i := y*img.Stride + x0*4
				for x := x0; x < x1; x++ {
					lum := (int(img.Pix[i])*299 + int(img.Pix[i+1])*587 + int(img.Pix[i+2])*114) / 1000
					total++
					if lum < 80 {
						dark++
					}
					i += 4
				}
			}
		}
		if total == 0 {
			return 0
		}
		return float64(dark) / float64(total)
	}
	ratio := ratioOf()
	// 弹层已出现但采样仍偏白时轮询多等几帧（浮层内容晚落帧）。
	deadline := time.Now().Add(1500 * time.Millisecond)
	for ratio < 0.15 && time.Now().Before(deadline) {
		settleFrames(r.c, 200*time.Millisecond)
		time.Sleep(80 * time.Millisecond)
		ratio = ratioOf()
	}
	pass := ratio >= 0.15
	r.add(caseName, "template:tooltip-dark", pass,
		fmt.Sprintf("锚点周边深色像素占比 %.3f ≥ 0.15（colorBgSpotlight）", ratio))
	injectLeave(r.c)
	time.Sleep(200 * time.Millisecond)
}

// tplAutocompleteSelect：聚焦输入过滤词 → 建议弹层出现 → 点第一条建议 →
// 输入框回填完整建议文本（antd AutoComplete 核心交互链）。
// 过滤词与期望回填取自断言的 text 字段（格式 "过滤词=期望回填"；
// 未带 = 时过滤词=期望文本）——target.text 只作定位锚。
func (r *specRunner) tplAutocompleteSelect(caseName string, t SpecTarget, as SpecAssertion) {
	keyword, expect := as.Text, as.Text
	if i := strings.Index(as.Text, "="); i > 0 {
		keyword, expect = as.Text[:i], as.Text[i+1:]
	}
	if keyword == "" {
		r.add(caseName, "template:autocomplete-select", false, "缺少过滤词（断言 text 字段，格式 过滤词=期望回填）")
		return
	}
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:autocomplete-select", false, "输入框不存在")
		return
	}
	p := clickPoint(n.BoundsInRoot(), nil)
	injectDown(r.c, p.X, p.Y)
	injectUp(r.c, p.X, p.Y)
	time.Sleep(200 * time.Millisecond)
	for _, ch := range keyword {
		injectChar(r.c, ch)
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(350 * time.Millisecond)
	base := r.overlayCount("")
	r.add(caseName, "template:autocomplete-select", base >= 1,
		fmt.Sprintf("键入「%s」后建议弹层出现（浮层 %d）", keyword, base))
	// 点弹层第一条建议（弹层锚定输入框下方，取输入框左缘 + 一行高的一半）。
	// 回填验证不能用原锚（占位文字在键入后已消失），按 label 不带文本重找。
	if base >= 1 {
		b := n.BoundsInRoot()
		item := geom.Pt(b.Min.X+30, b.Max.Y+15)
		injectDown(r.c, item.X, item.Y)
		injectUp(r.c, item.X, item.Y)
		time.Sleep(350 * time.Millisecond)
		// 回填验证不能用原锚（占位文字在键入后已消失），按 label+index
		// 重找——同一页有多个输入框时只按 label 会取到第一个（实测把
		// 相邻 demo 的输入框当成回填目标）。
		n2, ok2 := r.locate(SpecTarget{Label: t.Label, Index: t.Index})
		got := ""
		if ok2 {
			var sb strings.Builder
			n2.Walk(func(ch *scene.Node) bool {
				if sp := ch.Text(); sp != nil {
					sb.WriteString(sp.Src)
				}
				return true
			})
			got = sb.String()
		}
		pass := ok2 && nodeTextContains(n2, expect)
		r.add(caseName, "template:autocomplete-select", pass,
			fmt.Sprintf("点建议后输入框回填「%s」（实测 %q）", expect, got))
	}
	injectEsc(r.c)
	time.Sleep(150 * time.Millisecond)
}

// ── 工具 ────────────────────────────────────────────────────────────

func (r *specRunner) closeOverlays() {
	if overlayCountUI(r.c, "") == 0 {
		return
	}
	injectEsc(r.c)
	time.Sleep(120 * time.Millisecond)
	if overlayCountUI(r.c, "") > 0 {
		closeOverlaysUI(r.c)
		time.Sleep(120 * time.Millisecond)
	}
}

func (r *specRunner) overlayCount(band string) int {
	return overlayCountUI(r.c, band)
}

// overlayCountUI 在 UI 线程读取浮层数量（后台审计线程不得裸访问宿主）。
func overlayCountUI(c *wg.Container, band string) int {
	n := 0
	c.InvokeUI(func() {
		ov := c.Overlay()
		if ov == nil {
			return
		}
		if band == "" {
			n = ov.Count()
			return
		}
		want := bandOf(band)
		for _, e := range ov.Entries() {
			if e.Band == want {
				n++
			}
		}
	})
	return n
}

// closeOverlaysUI 在 UI 线程关闭全部层带浮层。
func closeOverlaysUI(c *wg.Container) {
	c.InvokeUI(func() {
		ov := c.Overlay()
		if ov == nil || ov.Count() == 0 {
			return
		}
		ov.CloseAll(theme.BandPopup)
		ov.CloseAll(theme.BandTooltip)
		ov.CloseAll(theme.BandModal)
		ov.CloseAll(theme.BandToast)
	})
}

func bandOf(name string) theme.Band {
	switch name {
	case "popup":
		return theme.BandPopup
	case "tooltip":
		return theme.BandTooltip
	case "modal":
		return theme.BandModal
	case "toast":
		return theme.BandToast
	}
	return theme.BandPopup
}

func (r *specRunner) scrollOffset() float32 {
	var off, area float32
	r.c.Walk(func(n *scene.Node) bool {
		o := n.ScrollOffset()
		if o == 0 {
			return true
		}
		if b := n.BoundsInRoot(); b.W()*b.H() > area {
			area = b.W() * b.H()
			off = o
		}
		return true
	})
	return off
}

// nodeScrollOffset 返回控件"内层滚动"偏移：优先目标子树内的滚动视口
// （TextArea 等虚拟化控件的行视口），没有则退到最近滚动祖先（页面）。
//
// 页面滚动与控件内滚动是两层语义：text 断言会被行缓存节点误导，
// innerScroll 用偏移变化给出数值证据。
func (r *specRunner) nodeScrollOffset(n *scene.Node) float32 {
	var inner *scene.Node
	n.Walk(func(x *scene.Node) bool {
		if x.Kind() == scene.KindScroll {
			inner = x
		}
		return true
	})
	if inner != nil {
		return inner.ScrollOffset()
	}
	for x := n.Parent(); x != nil; x = x.Parent() {
		if x.Kind() == scene.KindScroll {
			return x.ScrollOffset()
		}
	}
	return 0
}

// sampleRect 计算元素内采样区域（frac 为该元素内的相对矩形，默认整元素）。
func (r *specRunner) sampleRect(t *SpecTarget, frac []float32) geom.Rect {
	n, ok := r.locate(*t)
	if !ok {
		return geom.Rect{}
	}
	return nodeSampleRect(n, frac)
}

func nodeSampleRect(n *scene.Node, frac []float32) geom.Rect {
	b := n.BoundsInRoot()
	if len(frac) != 4 {
		return b
	}
	return geom.RectXYWH(b.Min.X+b.W()*frac[0], b.Min.Y+b.H()*frac[1], b.W()*frac[2], b.H()*frac[3])
}

// sampleInk 返回采样区平均色；细线目标（高≤2 或宽≤2）在范围外扩 1px
// 的带内取"墨迹最强"的一行/列。
//
// 为什么：1px 线节点的 bounds 会落在亚像素位置（如 y=56.4），光栅化把
// 线条画到相邻整数行，按 node 矩形逐行采样会读到背景行（实测
// card-divider #FEFEFE / divider #F8F8F8，线行偏移约 0.5px）。取带内
// 距离中位行最远的一行，等价于"线落在带内哪一行都能读到"，线缺失或
// 颜色错误仍然失败。
//
// 像素坐标一律经 pxr 换算到物理：S≠1 时细线厚 round(S) 物理行，外扩带
// 同步放大，保证"线落在带内哪一行都读得到"。
func (r *specRunner) sampleInk(img *image.RGBA, t *SpecTarget, rect geom.Rect) [3]float64 {
	n, ok := r.locate(*t)
	if !ok {
		return sampleRect(img, r.pxr(rect))
	}
	b := r.pxr(n.BoundsInRoot())
	pr := r.pxr(rect)
	// 细线判定按**物理**厚度 ≤2px（S=1 时即 DIP≤2，旧口径不变；缩放下
	// 细线设备厚 = max(1,round(S)) 行仍落在带内）。
	switch {
	case b.H() <= 2 && pr.W() > 0:
		return pickMaxInk(img, pr.Min.X, pr.Max.X,
			int(math.Floor(float64(b.Min.Y)))-1, int(math.Ceil(float64(b.Max.Y)))+1, true)
	case b.W() <= 2 && pr.H() > 0:
		return pickMaxInk(img, pr.Min.Y, pr.Max.Y,
			int(math.Floor(float64(b.Min.X)))-1, int(math.Ceil(float64(b.Max.X)))+1, false)
	}
	return sampleRect(img, pr)
}

// pickMaxInk 在 [start,end) 的逐行（或逐列）条带中取离中位带最远者。
func pickMaxInk(img *image.RGBA, lo, hi float32, start, end int, rows bool) [3]float64 {
	if hi <= lo || end <= start {
		return [3]float64{}
	}
	cands := make([][3]float64, 0, end-start)
	for i := start; i < end; i++ {
		var rr geom.Rect
		if rows {
			rr = geom.RectXYWH(lo, float32(i), hi-lo, 1)
		} else {
			rr = geom.RectXYWH(float32(i), lo, 1, hi-lo)
		}
		cands = append(cands, sampleRect(img, rr))
	}
	if len(cands) == 0 {
		return [3]float64{}
	}
	// 每通道中位数（候选通常是个位数行，插入排序即可）。
	mid := func(ch int) float64 {
		vals := make([]float64, len(cands))
		for i, c := range cands {
			vals[i] = c[ch]
		}
		for i := 1; i < len(vals); i++ {
			v := vals[i]
			j := i - 1
			for j >= 0 && vals[j] > v {
				vals[j+1] = vals[j]
				j--
			}
			vals[j+1] = v
		}
		return vals[len(vals)/2]
	}
	m := [3]float64{mid(0), mid(1), mid(2)}
	best, bestD := cands[0], -1.0
	for _, c := range cands {
		d := abs3Diff(c, m)
		if d > bestD {
			best, bestD = c, d
		}
	}
	return best
}

func sampleRect(img *image.RGBA, r geom.Rect) [3]float64 {
	if img == nil || r.IsEmpty() {
		return [3]float64{}
	}
	x0, y0 := int(r.Min.X), int(r.Min.Y)
	x1, y1 := int(r.Max.X), int(r.Max.Y)
	bounds := img.Bounds()
	if x0 < bounds.Min.X {
		x0 = bounds.Min.X
	}
	if y0 < bounds.Min.Y {
		y0 = bounds.Min.Y
	}
	if x1 > bounds.Max.X {
		x1 = bounds.Max.X
	}
	if y1 > bounds.Max.Y {
		y1 = bounds.Max.Y
	}
	if x1 <= x0 || y1 <= y0 {
		return [3]float64{}
	}
	var sum [3]int
	n := 0
	for y := y0; y < y1; y++ {
		i := y*img.Stride + x0*4
		for x := x0; x < x1; x++ {
			sum[0] += int(img.Pix[i])
			sum[1] += int(img.Pix[i+1])
			sum[2] += int(img.Pix[i+2])
			n++
			i += 4
		}
	}
	return [3]float64{float64(sum[0]) / float64(n), float64(sum[1]) / float64(n), float64(sum[2]) / float64(n)}
}

// borderWidthOf 沿元素中心列自上而下扫描：与内部色差 > 24 的连续像素段
// 长度即顶部边框宽度（抗锯齿边缘含在内，调用方按 ±1 容差判定）。
// 内部参考色取"边框之后、文字之前"的窄带（中心列 y∈[Min+5,Min+8]）：
// 直接取元素中心会把居中的文字当内部色，导致整段被误判成边框（实测 7px）。
func borderWidthOf(img *image.RGBA, rect geom.Rect) int {
	if img == nil || rect.IsEmpty() {
		return 0
	}
	cx := int((rect.Min.X + rect.Max.X) / 2)
	var sum [3]int
	n := 0
	for y := int(rect.Min.Y) + 5; y <= int(rect.Min.Y)+8 && y < img.Bounds().Dy(); y++ {
		px := img.RGBAAt(cx, y)
		sum[0] += int(px.R)
		sum[1] += int(px.G)
		sum[2] += int(px.B)
		n++
	}
	if n == 0 {
		return 0
	}
	inner := [3]float64{float64(sum[0]) / float64(n), float64(sum[1]) / float64(n), float64(sum[2]) / float64(n)}
	differs := func(y int) bool {
		px := img.RGBAAt(cx, y)
		v := [3]float64{float64(px.R), float64(px.G), float64(px.B)}
		return abs3Diff(v, inner) > 24
	}
	count, started := 0, false
	for y := int(rect.Min.Y); y < int(rect.Min.Y)+8 && y < img.Bounds().Dy(); y++ {
		if differs(y) {
			count++
			started = true
		} else if started {
			break
		}
	}
	return count
}

// borderColorOf 返回区域**左边缘**（垂直边中点行）的边框色。改为左缘扫描
// 的原因：顶行扫描有三类污染——①小宽盒（tag "Go"）正中列撞文字墨迹，GDI
// ClearType 亚像素 AA 会产生彩色边缘（实测 #B9FAFA 青边）；②16px 圆钮
// （radius=半宽）整条顶边都是弧，行均色必被稀释；③内部参考固定窄带在
// 16px 小盒上会撞勾/横杠。左缘中点行：盒边是几何描边（无文字）、圆左极点
// 切线垂直（该列恰好铺满）、内部参考取扫描窗内**众数列**（16 级量化分桶
// ——固定 +2..+4 列在窄盒上会撞文字彩边，实测 #DAE9FF）。found=false 表示
// 前 4 列与参考色无明显差异（无边框）。
func borderColorOf(img *image.RGBA, rect geom.Rect) ([3]float64, bool) {
	if img == nil || rect.IsEmpty() {
		return [3]float64{}, false
	}
	cy := int(rect.Min.Y + rect.H()/2)
	if cy >= img.Bounds().Dy() {
		return [3]float64{}, false
	}
	px := func(x int) [3]float64 {
		i := cy*img.Stride + x*4
		return [3]float64{float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])}
	}
	cols := make([][3]float64, 0, 5)
	for x := int(rect.Min.X); x < int(rect.Min.X)+4 && x < img.Bounds().Dx(); x++ {
		cols = append(cols, px(x))
	}
	// 众数列：16 级量化分桶——边框 1 列 vs 背景 3+ 列，众数=内部参考色。
	buckets := map[[3]int]*struct {
		v   [3]float64
		cnt int
	}{}
	for _, v := range cols {
		var key [3]int
		for c := 0; c < 3; c++ {
			key[c] = int(v[c]) / 16
		}
		b, ok := buckets[key]
		if !ok {
			b = &struct {
				v   [3]float64
				cnt int
			}{}
			buckets[key] = b
		}
		b.v[0] += v[0]
		b.v[1] += v[1]
		b.v[2] += v[2]
		b.cnt++
	}
	var inner [3]float64
	maxCnt := 0
	for _, b := range buckets {
		if b.cnt > maxCnt {
			maxCnt = b.cnt
			inner = [3]float64{b.v[0] / float64(b.cnt), b.v[1] / float64(b.cnt), b.v[2] / float64(b.cnt)}
		}
	}
	best, bestD := [3]float64{}, -1.0
	for _, v := range cols {
		if d := abs3Diff(v, inner); d > bestD {
			bestD, best = d, v
		}
	}
	return best, bestD > 12
}

// colorRatioOf 返回区域内"命中目标色或它的 AA 混合像素"的占比。
//
// 判定两种像素：
//  1. 与目标色每通道差 <= tol（核心色）；
//  2. 落在"元素主背景色 → 目标色"的线性混合线上（t>=0.18，残余色差
//     <=12）：灰度/亚像素 AA 的边缘像素本质是这两色的逐通道插值，
//     旧口径只数核心像素会让 12px 文字几乎为零（avatar 实测 0.008）。
//
// 背景取区域内量化众数色（采样上限 4096 点）；异色（不在混合线上）仍
// 不计——这是 AA 渲染下的测量口径修正，不是放宽阈值。
func colorRatioOf(img *image.RGBA, rect geom.Rect, want geom.Color, tol float64) float64 {
	if img == nil || rect.IsEmpty() {
		return 0
	}
	w := [3]float64{float64(want.R), float64(want.G), float64(want.B)}
	x0, y0 := int(rect.Min.X), int(rect.Min.Y)
	x1, y1 := int(rect.Max.X), int(rect.Max.Y)
	bounds := img.Bounds()
	if x0 < bounds.Min.X {
		x0 = bounds.Min.X
	}
	if y0 < bounds.Min.Y {
		y0 = bounds.Min.Y
	}
	if x1 > bounds.Max.X {
		x1 = bounds.Max.X
	}
	if y1 > bounds.Max.Y {
		y1 = bounds.Max.Y
	}
	if x1 <= x0 || y1 <= y0 {
		return 0
	}

	type bgAcc struct {
		v [3]float64
		n int
	}
	buckets := make(map[[3]uint8]*bgAcc, 64)
	step := 1
	if area := (x1 - x0) * (y1 - y0); area > 4096 {
		step = area / 4096
		if step < 1 {
			step = 1
		}
	}
	for y := y0; y < y1; y += step {
		i := y*img.Stride + x0*4
		for x := x0; x < x1; x += step {
			v := [3]float64{float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])}
			q := [3]uint8{img.Pix[i] >> 4, img.Pix[i+1] >> 4, img.Pix[i+2] >> 4}
			a := buckets[q]
			if a == nil {
				a = &bgAcc{}
				buckets[q] = a
			}
			a.v[0] += v[0]
			a.v[1] += v[1]
			a.v[2] += v[2]
			a.n++
			i += step * 4
		}
	}
	bg := [3]float64{}
	best := 0
	for _, a := range buckets {
		if a.n > best {
			best = a.n
			bg = [3]float64{a.v[0] / float64(a.n), a.v[1] / float64(a.n), a.v[2] / float64(a.n)}
		}
	}
	dir := [3]float64{w[0] - bg[0], w[1] - bg[1], w[2] - bg[2]}
	dir2 := dir[0]*dir[0] + dir[1]*dir[1] + dir[2]*dir[2]
	useLine := dir2 > 12*12

	total, hit := 0, 0
	for y := y0; y < y1; y++ {
		i := y*img.Stride + x0*4
		for x := x0; x < x1; x++ {
			v := [3]float64{float64(img.Pix[i]), float64(img.Pix[i+1]), float64(img.Pix[i+2])}
			if abs3Diff(v, w) <= tol {
				hit++
			} else if useLine {
				d := [3]float64{v[0] - bg[0], v[1] - bg[1], v[2] - bg[2]}
				t := (d[0]*dir[0] + d[1]*dir[1] + d[2]*dir[2]) / dir2
				if t >= 0.18 && t <= 1.05 {
					ex := abs3Diff([3]float64{bg[0] + t*dir[0], bg[1] + t*dir[1], bg[2] + t*dir[2]}, v)
					if ex <= 12 {
						hit++
					}
				}
			}
			total++
			i += 4
		}
	}
	if total == 0 {
		return 0
	}
	return float64(hit) / float64(total)
}

func abs3Diff(a, b [3]float64) float64 {
	peak := 0.0
	for i := 0; i < 3; i++ {
		d := a[i] - b[i]
		if d < 0 {
			d = -d
		}
		if d > peak {
			peak = d
		}
	}
	return peak
}

func fmtHex(c [3]float64) string {
	return fmt.Sprintf("#%02X%02X%02X", int(c[0]+0.5), int(c[1]+0.5), int(c[2]+0.5))
}

// parseExpectedColor 解析 {"token": name} / {"hex": "#RRGGBB", "note": ...} / "#RRGGBB"。
func parseExpectedColor(v any) (geom.Color, string, bool) {
	switch e := v.(type) {
	case string:
		return hexColor(e)
	case map[string]any:
		if tok, ok := e["token"].(string); ok {
			col, ok2 := tokenColor(tok)
			return col, "token:" + tok, ok2
		}
		if hex, ok := e["hex"].(string); ok {
			col, hnote, ok2 := hexColor(hex)
			note, _ := e["note"].(string)
			if note == "" {
				note = hnote
			}
			return col, note, ok2
		}
	}
	return geom.Color{}, "", false
}

func hexColor(s string) (geom.Color, string, bool) {
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return geom.Color{}, "", false
	}
	var r, g, b uint8
	_, err := fmt.Sscanf(s, "%02X%02X%02X", &r, &g, &b)
	if err != nil {
		return geom.Color{}, "", false
	}
	return geom.RGBA(r, g, b), "#" + s, true
}

// tokenColor 按字段名解析主题色板（定制主题的窗应改用 hex + note）。
func tokenColor(name string) (geom.Color, bool) {
	tokens := theme.Default().Color
	f := reflect.ValueOf(tokens).FieldByName(name)
	if !f.IsValid() {
		return geom.Color{}, false
	}
	col, ok := f.Interface().(geom.Color)
	return col, ok
}

// hoverAt 把指针移入指定位置（无按键移动）。
func hoverAt(c *wg.Container, x, y float32) {
	p := geom.Pt(x, y)
	c.PushEvent(&input.PointerEvent{
		Kind: input.PointerHover, Pointer: input.MousePointer, Device: input.DeviceMouse,
		Pos: p, PosRoot: p, Time: time.Now(),
	})
}

// tplSliderJump：点击轨道取值（antd 语义），值已等于点击位置时换位置再验。
func (r *specRunner) tplSliderJump(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:slider-jump", false, "目标不存在")
		return
	}
	rect := n.BoundsInRoot()
	before := grab(r.c)
	try := func(frac float64) float64 {
		p := clickPoint(rect, []float32{float32(frac), 0.5})
		injectDown(r.c, p.X, p.Y)
		time.Sleep(60 * time.Millisecond)
		injectUp(r.c, p.X, p.Y)
		time.Sleep(300 * time.Millisecond)
		return regionChanged(before, grab(r.c), r.pxr(rect))
	}
	ratio := try(0.25)
	if ratio < 0.02 {
		ratio = try(0.90)
	}
	r.add(caseName, "template:slider-jump", ratio >= 0.02,
		fmt.Sprintf("取值变化 %.3f ≥ 0.020", ratio))
}

// tplRateSet：点击第 k 星后该星为 Warning 色、下一颗为 SurfaceActive。
func (r *specRunner) tplRateSet(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:rate-set", false, "目标不存在")
		return
	}
	p := clickPoint(n.BoundsInRoot(), nil)
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	injectLeave(r.c)
	time.Sleep(300 * time.Millisecond)

	img := grab(r.c)
	picked := func(n2 *scene.Node) [3]float64 {
		return sampleRect(img, r.pxr(nodeSampleRect(n2, []float32{0.35, 0.35, 0.30, 0.30})))
	}
	n2, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:rate-set", false, "重建后目标不存在")
		return
	}
	warn, ok1 := tokenColor("Warning")
	active, ok2 := tokenColor("SurfaceActive")
	if !ok1 || !ok2 {
		r.add(caseName, "template:rate-set", false, "主题 token 缺失")
		return
	}
	avg := picked(n2)
	pass := abs3Diff(avg, [3]float64{float64(warn.R), float64(warn.G), float64(warn.B)}) <= 48
	r.add(caseName, "template:rate-set", pass,
		fmt.Sprintf("被点星 %s ≈ token Warning", fmtHex(avg)))

	next := SpecTarget{Label: t.Label, Disabled: t.Disabled, Index: t.Index + 1}
	if n3, ok := r.locate(next); ok {
		avg2 := picked(n3)
		pass2 := abs3Diff(avg2, [3]float64{float64(active.R), float64(active.G), float64(active.B)}) <= 48
		r.add(caseName, "template:rate-set", pass2,
			fmt.Sprintf("下一颗星 %s ≈ token SurfaceActive", fmtHex(avg2)))
	}
}

// tplSegmentSelect：点击未选中项选中迁移；点已选中项则改点同组邻居。
func (r *specRunner) tplSegmentSelect(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:segment-select", false, "目标不存在")
		return
	}
	rect := n.BoundsInRoot()
	before := grab(r.c)
	p := clickPoint(rect, nil)
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	time.Sleep(300 * time.Millisecond)
	ratio := regionChanged(before, grab(r.c), r.pxr(rect))
	if ratio >= 0.02 {
		r.add(caseName, "template:segment-select", true, fmt.Sprintf("点击选中变化 %.3f", ratio))
		return
	}
	// 已选中项点击无变化属正确：改点同组邻居，验证指示迁移。
	off := 0
	if t.Index == 0 {
		off = 1
	}
	neighbor := SpecTarget{Label: t.Label, Disabled: t.Disabled, Index: off}
	if _, ok := r.locate(neighbor); ok {
		// 邻居可能在另一屏：先滚入可视域再点（跨 demo 的同类元素）。
		r.ensureVisible(neighbor)
		if n2, ok2 := r.locate(neighbor); ok2 {
			p2 := clickPoint(n2.BoundsInRoot(), nil)
			injectDown(r.c, p2.X, p2.Y)
			time.Sleep(60 * time.Millisecond)
			injectUp(r.c, p2.X, p2.Y)
			time.Sleep(300 * time.Millisecond)
			frame := frameChanged(before, grab(r.c))
			r.add(caseName, "template:segment-select", frame >= 0.0005,
				fmt.Sprintf("邻居切换全帧变化 %.4f ≥ 0.0005", frame))
			return
		}
	}
	r.add(caseName, "template:segment-select", false, "无可用邻居")
}

// tplTreeNodeSelect：点击节点后节点背景 ≈ token Selection（同表格行语义）。
func (r *specRunner) tplTreeNodeSelect(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:tree-node-select", false, "目标不存在")
		return
	}
	p := clickPoint(n.BoundsInRoot(), nil)
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	injectLeave(r.c)
	time.Sleep(300 * time.Millisecond)
	n2, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:tree-node-select", false, "重建后目标不存在")
		return
	}
	avg := sampleRect(grab(r.c), r.pxr(nodeSampleRect(n2, []float32{0.05, 0.05, 0.90, 0.15})))
	want, ok := tokenColor("Selection")
	pass := ok && abs3Diff(avg, [3]float64{float64(want.R), float64(want.G), float64(want.B)}) <= 20
	r.add(caseName, "template:tree-node-select", pass,
		fmt.Sprintf("节点背景 %s ≈ token Selection", fmtHex(avg)))
}

// tplButtonPress：按下期间出现 :active 色（colorPrimaryActive），
// 且占比必须显著高于 hover 基线——这是"点击有压下效果"的判据。
func (r *specRunner) tplButtonPress(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:button-press", false, "目标不存在")
		return
	}
	rect := n.BoundsInRoot()
	p := clickPoint(rect, nil)
	// 先移出并等落帧：上一 case 若残留 pressed/hover（injectUp 丢失等），
	// 此处 hover 抓到的 before 会是 active/hover 态（实测 before=0.867
	// 已接近按下色），导致 delta 不足。清空后基线必为普通态。
	injectLeave(r.c)
	settleFrames(r.c, 200*time.Millisecond)
	if n2, ok2 := r.locate(t); ok2 {
		n = n2
		rect = n.BoundsInRoot()
		p = clickPoint(rect, nil)
	}
	hoverAt(r.c, p.X, p.Y)
	// hover 只需落一帧（单轮短等，避免双轮空等拖慢审计总时长）。
	f0 := r.c.PresentStats().Frames
	deadline := time.Now().Add(150 * time.Millisecond)
	for r.c.PresentStats().Frames <= f0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(240 * time.Millisecond)
	before := grab(r.c)
	injectDown(r.c, p.X, p.Y)
	// 按下态重建→呈现需要落帧：高负载下固定 150ms 可能抓到 hover 旧帧
	//（active 色占比 0.007 未达 +0.02 实证）。先等帧推进，再抓；仍不足
	// 则轮询多等几帧（最多 1.5s），不削弱断言。
	f1 := r.c.PresentStats().Frames
	d2 := time.Now().Add(150 * time.Millisecond)
	for r.c.PresentStats().Frames <= f1 && time.Now().Before(d2) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(150 * time.Millisecond)
	active, ok := tokenColor("PrimaryActive")
	if !ok {
		injectUp(r.c, p.X, p.Y)
		injectLeave(r.c)
		r.add(caseName, "template:button-press", false, "主题 token 缺失")
		return
	}
	mid := grab(r.c)
	pollDeadline := time.Now().Add(1500 * time.Millisecond)
	// 判色容差 24：Primary(#1677ff) 与 PrimaryActive(#0958d9) 最大通道差
	// 38——容差 40 会把 hover 主色整片算作 active（占比≈整圆，基线
	// 0.736/按下 0.746 差 <0.02 实证），且该差值随抗锯齿边缘占比漂移。
	// 24 < 38 后 hover 基线≈0、按下为实心区占比，判据恢复机制性。
	const activeTol = 24
	for colorRatioOf(mid, r.pxr(rect), active, activeTol) < 0.02 && time.Now().Before(pollDeadline) {
		settleFrames(r.c, 200*time.Millisecond)
		time.Sleep(100 * time.Millisecond)
		mid = grab(r.c)
	}
	injectUp(r.c, p.X, p.Y)
	injectLeave(r.c)
	time.Sleep(200 * time.Millisecond)

	rBefore := colorRatioOf(before, r.pxr(rect), active, activeTol)
	rMid := colorRatioOf(mid, r.pxr(rect), active, activeTol)
	pass := rMid-rBefore >= 0.02
	r.add(caseName, "template:button-press", pass,
		fmt.Sprintf("按下 active 色占比 %.3f（hover 基线 %.3f，需 +0.02）", rMid, rBefore))
}

// tplSpinnerSpin：点击触发 loading 后间隔抓两帧，图标区必须持续变化（在转）。
// saveCropRGBA 裁剪并放大导出 RGBA 区域（spinner 诊断用，WG_SPIN_DEBUG 门控）。
func saveCropRGBA(img *image.RGBA, r geom.Rect, path string) {
	if img == nil {
		return
	}
	x0, y0 := int(r.Min.X), int(r.Min.Y)
	w, h := int(r.Max.X-r.Min.X), int(r.Max.Y-r.Min.Y)
	if x0 < 0 || y0 < 0 || w <= 0 || h <= 0 || x0+w > img.Bounds().Dx() || y0+h > img.Bounds().Dy() {
		return
	}
	const sc = 4
	out := image.NewRGBA(image.Rect(0, 0, w*sc, h*sc))
	for y := 0; y < h*sc; y++ {
		for x := 0; x < w*sc; x++ {
			out.Set(x, y, img.RGBAAt(x0+x/sc, y0+y/sc))
		}
	}
	savePNG(out, path)
}

// 参数由断言 text 字段携带："no-still" = 持续动画目标（Spin 组件等，
// 无 loading 结束概念），跳过点击触发与静止对判定，只验证帧差非零。
func (r *specRunner) tplSpinnerSpin(caseName string, t SpecTarget, as SpecAssertion) {
	stillCheck := as.Text != "no-still"
	var n *scene.Node
	var ok bool
	var rect geom.Rect
	if stillCheck {
		n, ok = r.locate(t)
		if !ok {
			r.add(caseName, "template:spinner-spin", false, "触发按钮不存在")
			return
		}
		rect = n.BoundsInRoot()
		p := clickPoint(rect, nil)
		injectDown(r.c, p.X, p.Y)
		time.Sleep(60 * time.Millisecond)
		injectUp(r.c, p.X, p.Y)
		// 立即移出指针：hover 清除是一次性跳变，若留在"静止对"采样前才做，
		// 悬停样式恢复会整段计入静止帧差（实测 0.288，把判据淹了）。
		injectLeave(r.c)
		time.Sleep(300 * time.Millisecond)
		// 点击触发的重建会替换目标节点（局部槽位重建同样换内容节点）：
		// 旧节点已脱离场景树，BoundsInRoot 会回落到原点；重新定位取新节点。
		if n2, ok2 := r.locate(t); ok2 {
			n = n2
		}
	} else {
		n, ok = r.locate(t)
		if !ok {
			r.add(caseName, "template:spinner-spin", false, "目标不存在")
			return
		}
		rect = n.BoundsInRoot()
	}

	// 采样框稍大于图标槽（0.06..0.34 × 0.20..0.80）：弧线扫过整槽，
	// 采样框只框弧线本体会把"扫出框"的变化漏掉。
	iconRect := r.pxr(nodeSampleRect(n, []float32{0.06, 0.20, 0.28, 0.60}))

	// 相对判据：loading 中两帧必须有差异，loading 结束后的静止两帧必须一致。
	// 弧线细（1.2px）且半透明，逐像素阈值计数会漏掉小相位差（实测 0.000），
	// 改用平均绝对差 + 500ms 观察窗 × 3 采样取最大：225° 相位差下弧线
	// 扫过整槽，meanAbsDiff 显著非零；静止帧 ≈ 0。
	f0 := r.c.PresentStats().Frames
	a := grab(r.c)
	time.Sleep(500 * time.Millisecond)
	b := grab(r.c)
	time.Sleep(500 * time.Millisecond)
	c2 := grab(r.c)
	f1 := r.c.PresentStats().Frames
	movingAB := meanAbsDiff(a, b, iconRect)
	movingBC := meanAbsDiff(b, c2, iconRect)
	movingAC := meanAbsDiff(a, c2, iconRect)
	if os.Getenv("WG_SPIN_DEBUG") != "" {
		dbg := geom.RectXYWH(rect.Min.X-4, rect.Min.Y-4, rect.W()+8, rect.H()+8)
		dbg = r.pxr(dbg)
		saveCropRGBA(a, dbg, ".shots/audit/button/audit-spin-a.png")
		saveCropRGBA(b, dbg, ".shots/audit/button/audit-spin-b.png")
		saveCropRGBA(c2, dbg, ".shots/audit/button/audit-spin-c.png")
	}
	moving := movingAB
	if movingBC > moving {
		moving = movingBC
	}
	if movingAC > moving {
		moving = movingAC
	}

	still := 0.0
	if stillCheck {
		time.Sleep(1200 * time.Millisecond) // 等 demo 的 2s loading 结束并重建完
		d2 := grab(r.c)
		time.Sleep(500 * time.Millisecond)
		e2 := grab(r.c)
		still = meanAbsDiff(d2, e2, iconRect)
	}
	pass := moving >= 0.5 && f1 > f0 && (!stillCheck || moving > still*2+0.2)
	r.add(caseName, "template:spinner-spin", pass,
		fmt.Sprintf("loading meanAbsDiff %.2f/%.2f/%.2f vs 静止 %.2f（帧 %d→%d，需 moving≥0.5 且 >2×静止+0.2）",
			movingAB, movingBC, movingAC, still, f0, f1))
}

// tplAnimate：通用动态效果断言（spinner-spin 之外的所有动画形态）。
//
// 对目标区域连续抓多帧，逐像素平均绝对差（meanAbsDiff）必须持续非零
// 且帧号必须增长——"动态效果是否存在"的数值判据。frame 采样区间用
// frac（默认全框）；窗口帧数/间隔可调（Skeleton 呼吸 1.4s 周期需
// 长窗口才能扫过完整半周期）。阈值默认 0.3（透明度摆动等大面积
// 动画差值大；细弧线类请用 spinner-spin 或调低 minDiff）。
//
// 注意：采样区间内若有非动画内容（文字墨迹等静态元素），会拉高基线
// 掩盖动画差异——目标锚应选动画本体区域（如 Skeleton 条组整体）。
func (r *specRunner) tplAnimate(caseName string, t SpecTarget, as SpecAssertion) {
	if _, ok := r.locate(t); !ok {
		r.add(caseName, "template:animate", false, "目标不存在："+targetDesc(&t))
		return
	}
	rect := r.sampleRect(&t, as.Frac)
	pxRect := r.pxr(rect)
	interval := 500 * time.Millisecond
	if as.Tol != nil { // 复用 tol 字段作"帧间隔 ms"的便捷通道（模板专用）
		interval = time.Duration(*as.Tol) * time.Millisecond
	}
	frames := 4
	minDiff := 0.3
	if as.MinRatio != nil {
		minDiff = float64(*as.MinRatio)
	}
	f0 := r.c.PresentStats().Frames
	prev := grab(r.c)
	diffs := make([]float64, 0, frames)
	var last *image.RGBA
	last = prev
	for i := 1; i < frames; i++ {
		time.Sleep(interval)
		cur := grab(r.c)
		diffs = append(diffs, meanAbsDiff(last, cur, pxRect))
		last = cur
	}
	f1 := r.c.PresentStats().Frames
	peak := 0.0
	for _, d := range diffs {
		if d > peak {
			peak = d
		}
	}
	// 判据：帧号增长（动画确实在请求帧）+ 窗口内峰值差非零（画面在变化）。
	pass := f1 > f0 && peak >= minDiff
	r.add(caseName, "template:animate", pass,
		fmt.Sprintf("窗口 %d 帧×%v 逐帧差 %.3f 峰值 %.3f ≥ %.3f（帧 %d→%d）",
			frames-1, interval, diffs, peak, minDiff, f0, f1))
}

// tplCollapseToggle：点击表头展开/收起，内容区大面积变化。
func (r *specRunner) tplCollapseToggle(caseName string, t SpecTarget) {
	n, ok := r.locate(t)
	if !ok {
		r.add(caseName, "template:collapse-toggle", false, "目标不存在")
		return
	}
	before := grab(r.c)
	p := clickPoint(n.BoundsInRoot(), nil)
	injectDown(r.c, p.X, p.Y)
	time.Sleep(60 * time.Millisecond)
	injectUp(r.c, p.X, p.Y)
	injectLeave(r.c)
	time.Sleep(400 * time.Millisecond)
	frame := frameChanged(before, grab(r.c))
	r.add(caseName, "template:collapse-toggle", frame >= 0.001,
		fmt.Sprintf("展开/收起全帧变化 %.4f ≥ 0.001", frame))
}
