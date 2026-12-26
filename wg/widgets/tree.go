package widgets

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/input"
	"github.com/energye/lcl/wg/scene"
	"github.com/energye/lcl/wg/text"
	"github.com/energye/lcl/wg/ui"
)

// ── Tree：可展开树 ────────────────────────────────────────────────

// TreeNode 是树节点。Children 为空的节点是叶子。
type TreeNode struct {
	Key      string
	Label    string
	Children []TreeNode
}

// Tree 是可展开树。Expanded 存展开节点的 Key 集合；Selected 为选中 Key；
// SelectedSet 是多选集合（TreeSelect 多选 tags 用，与 Selected 独立读取）。
type Tree struct {
	controlBase
	Nodes    []TreeNode
	Expanded map[string]bool
	Selected string
	// SelectedSet 多行选中高亮（优先级低于 Selected——非空时多行同亮）。
	SelectedSet map[string]bool
	Indent      float32
	RowH        float32
	Width       float32
	OnSelect    func(key string)
	OnToggle    func(key string, expanded bool)

	// Checkable 复选模式（antd checkable）：每行复选框是 **Checkbox 组件
	// 实例**（组合复用——hover 主色边框/indeterminate 半选/Space 键/禁用态
	// 全部白拿）。点击勾选/取消，Checked 集合变化时触发 OnCheck。
	Checkable bool
	// Disabled 禁用整棵树交互（不可勾选/展开/选中，视觉灰置）。
	Disabled bool
	// CheckStrictly 父子勾选是否解除关联（antd checkStrictly）：
	// false（默认）= **级联**——勾父全选子孙、子孙全选时父自动勾、
	// 部分选时父半选（Checkbox.Indeterminate）；true = 独立勾选（旧行为）。
	CheckStrictly bool
	// Checked 是勾选节点的 Key 集合（Checkable 模式下读写；级联模式下
	// 勾选父节点时子孙 Key 也会写入）。
	Checked map[string]bool
	OnCheck func(checkedKeys []string)

	// TapDownExec 浮层内嵌模式（TreeSelect 同款）：行点击 **down 即执行**
	// 而非 GestureDetector tap 配对——浮层内 tap 配对不可靠（Dropdown/
	// DatePicker 轮结论）。独立 Tree 窗（内容树）保持默认 false。
	TapDownExec bool

	// LoadData 异步加载子节点注入（antd loadData 直译——wg 无网络层，
	// 宿主闭包从内存/文件/模拟源取数据）：**首次展开**未加载的无子节点
	// 时触发；同步模式返回子节点直接挂载，异步模式返回 nil、宿主取数后
	// 调 SetChildren(key, children) 挂载（AfterFunc 延迟——模拟网络）。
	// LoadedKeys 标记已触发节点不重复加载。
	LoadData   func(key string) []TreeNode
	LoadedKeys map[string]bool
	// loadingKeys 加载中集合（渲染 loading 态——箭头转 loading 旋转）。
	loadingKeys map[string]bool

	taps []*ui.GestureDetector
	// checks 跨 Build 持有复选框实例（按 Key 池化）：Build 内新建实例
	// 会让 hover 态随重建丢失（Pagination/Tabs 先例）。
	checks map[string]*Checkbox
	// showCtx 最近 Build 上下文：异步加载的延迟挂载只经它投递回 UI 线程。
	showCtx *ui.BuildContext
	// hoverKey 行悬停（antd Tree node hover 浅灰底；选中行不叠 hover）。
	hoverKey string
}

// NewTree 创建树。
func NewTree(nodes []TreeNode) *Tree {
	return &Tree{
		Nodes: nodes, Expanded: make(map[string]bool),
		Checked: make(map[string]bool),
		Indent:  18, RowH: 28, Width: 240,
	}
}

// Toggle 展开/收起节点。
func (t *Tree) Toggle(key string) {
	next := !t.Expanded[key]
	t.Expanded[key] = next
	t.MarkDirty()
	if t.OnToggle != nil {
		t.OnToggle(key, next)
	}
}

// needLoad 判断节点是否需要异步加载（antd loadData 语义）：LoadData
// 注入、未加载过、当前无子节点——三者同时成立才触发（有静态 Children
// 的节点不触发）。
func (t *Tree) needLoad(key string) bool {
	if t.LoadData == nil || t.LoadedKeys[key] {
		return false
	}
	var walk func(ns []TreeNode) *TreeNode
	walk = func(ns []TreeNode) *TreeNode {
		for i := range ns {
			if ns[i].Key == key {
				return &ns[i]
			}
			if r := walk(ns[i].Children); r != nil {
				return r
			}
		}
		return nil
	}
	n := walk(t.Nodes)
	return n != nil && len(n.Children) == 0
}

// SetChildren 挂载异步加载的子节点（宿主取数完成后调用——直接改 Nodes
// 树上该节点的 Children；MarkDirty 重建渲染）。加载中态同时清除。
func (t *Tree) SetChildren(key string, children []TreeNode) {
	var set func(ns []TreeNode) bool
	set = func(ns []TreeNode) bool {
		for i := range ns {
			if ns[i].Key == key {
				ns[i].Children = children
				return true
			}
			if set(ns[i].Children) {
				return true
			}
		}
		return false
	}
	if set(t.Nodes) {
		if t.loadingKeys != nil {
			delete(t.loadingKeys, key)
		}
		t.LoadedKeys[key] = true
		t.MarkDirty()
	}
}

// triggerLoad 首次展开触发异步加载（同步返回数据直接挂载；异步由宿主
// AfterFunc 延迟 SetChildren——antd loading 态期间箭头转 loading）。
func (t *Tree) triggerLoad(key string) {
	if t.loadingKeys == nil {
		t.loadingKeys = map[string]bool{}
	}
	t.loadingKeys[key] = true
	t.MarkDirty() // 箭头转 loading 态
	if t.LoadedKeys == nil {
		t.LoadedKeys = map[string]bool{}
	}
	// LoadedKeys 在 triggerLoad 即置位（防重复触发；SetChildren 兜底重置
	// loading 态）。
	t.LoadedKeys[key] = true
	kids := t.LoadData(key)
	if kids != nil {
		// 同步模式：延迟一拍挂载（Toggle 的 MarkDirty 已入队，挂载走
		// 同一重建帧——直改会与本帧渲染竞争）；只投递，挂载在 UI 线程执行。
		uiPost(t.showCtx, func() { t.SetChildren(key, kids) })
	}
}

// SyncChecked 重算全部父链的勾选/半选态（级联模式下外部直接改 Checked
// map 后调用——预置状态、程序化勾选都需要，否则父节点半选不生效）。
func (t *Tree) SyncChecked() {
	for _, n := range t.Nodes {
		t.syncAncestors(t.Nodes, n.Key)
	}
	t.MarkDirty()
}

// collectDescendants 收集 key 节点的全部子孙 Key（含自身）。
func (t *Tree) collectDescendants(nodes []TreeNode, key string, out *[]string) bool {
	for _, n := range nodes {
		if n.Key == key {
			var walk func(ns []TreeNode)
			walk = func(ns []TreeNode) {
				for _, c := range ns {
					*out = append(*out, c.Key)
					walk(c.Children)
				}
			}
			*out = append(*out, n.Key)
			walk(n.Children)
			return true
		}
		if t.collectDescendants(n.Children, key, out) {
			return true
		}
	}
	return false
}

// findParent 返回 key 的父节点（根层返回 nil）。
func (t *Tree) findParent(nodes []TreeNode, key string) *TreeNode {
	for i := range nodes {
		n := &nodes[i]
		for _, c := range n.Children {
			if c.Key == key {
				return n
			}
		}
		if p := t.findParent(n.Children, key); p != nil {
			return p
		}
	}
	return nil
}

// syncAncestors 级联模式下的父链同步：全选→父勾、部分→父半选（写
// Indeterminate 进池化 Checkbox）、全不选→父清。
func (t *Tree) syncAncestors(nodes []TreeNode, key string) {
	p := t.findParent(nodes, key)
	if p == nil {
		return
	}
	total, on := 0, 0
	var walk func(ns []TreeNode)
	walk = func(ns []TreeNode) {
		for _, c := range ns {
			total++
			if t.Checked[c.Key] {
				on++
			}
			walk(c.Children)
		}
	}
	walk(p.Children)
	cb := t.checks[p.Key]
	switch {
	case on == 0:
		t.Checked[p.Key] = false
		if cb != nil {
			cb.Indeterminate = false
		}
	case on == total:
		t.Checked[p.Key] = true
		if cb != nil {
			cb.Indeterminate = false
		}
	default:
		t.Checked[p.Key] = false
		if cb != nil {
			cb.Indeterminate = true
		}
	}
	t.syncAncestors(nodes, p.Key)
}

// Build 实现 ui.Widget。
func (t *Tree) Build(ctx *ui.BuildContext) *scene.Node {
	ctx.BindState(t)
	t.showCtx = ctx
	th := ctx.ThemeOr()
	col := scene.Flex(scene.Vertical, 0).SetWidth(t.Width)
	t.taps = t.taps[:0]

	var addNodes func(nodes []TreeNode, depth int)
	addNodes = func(nodes []TreeNode, depth int) {
		for i := range nodes {
			n := nodes[i]
			row := scene.Flex(scene.Horizontal, 4).SetHeight(t.RowH).SetWidth(t.Width)
			row.SetKey(t.instanceKey() + "|node|" + n.Key)
			hasKids := len(n.Children) > 0
			// 异步加载（antd loadData）：可加载节点（LoadData 注入+未加载+
			// 无静态 Children）显示展开箭头——点击展开触发 LoadData；加载
			// 中箭头转 loading（旋转 Icon）。
			loadable := t.LoadData != nil && !t.LoadedKeys[n.Key] && !hasKids
			loading := t.loadingKeys != nil && t.loadingKeys[n.Key]
			arrow := ""
			if hasKids || loadable {
				if loading {
					arrow = "◐" // loading 占位（真实旋转走 Icon Spin——行内
				} else if t.Expanded[n.Key] {
					arrow = "▾"
				} else {
					arrow = "▸"
				}
			}
			// 缩进 + 展开箭头
			prefix := ""
			for k := 0; k < depth; k++ {
				prefix += "  "
			}
			prefix += arrow
			pl := text.LayoutText(prefix, ui.FontOf(th, th.Font.SizeSM), text.Options{})
			pt := scene.Text(scene.TextSpec{Src: prefix, Layout: pl, Color: th.Color.TextMuted})
			pt.SetMargin(geom.InLTRB(float32(depth)*t.Indent+2, (t.RowH-pl.Size.H)/2, 0, 0))
			row.Add(pt)

			// 复选模式：缩进/箭头后嵌 Checkbox 组件实例（池化按 Key）。
			// CheckStrictly=true 独立勾选；false（默认）级联——勾父全选
			// 子孙、子孙联动父链（全选勾/部分半选/全不选清）。
			if t.Checkable {
				if t.checks == nil {
					t.checks = make(map[string]*Checkbox)
				}
				ckey := n.Key
				cb := t.checks[ckey]
				if cb == nil {
					cb = &Checkbox{}
					cb.OnChange = func(on bool) {
						if t.Checked == nil {
							t.Checked = make(map[string]bool)
						}
						if t.CheckStrictly {
							t.Checked[ckey] = on
						} else {
							var keys []string
							t.collectDescendants(t.Nodes, ckey, &keys)
							for _, k := range keys {
								t.Checked[k] = on
							}
							t.syncAncestors(t.Nodes, ckey)
						}
						t.MarkDirty()
						if t.OnCheck != nil {
							keys := make([]string, 0, len(t.Checked))
							for k, v := range t.Checked {
								if v {
									keys = append(keys, k)
								}
							}
							t.OnCheck(keys)
						}
					}
					t.checks[ckey] = cb
				}
				wantChecked := t.Checked[n.Key] // map 是真相源，每次同步
				changed := cb.Checked != wantChecked || cb.Disabled != t.Disabled
				cb.Checked = wantChecked
				cb.Disabled = t.Disabled
				// 级联模式下半选态从 Checked 集合推导（外部直接改 map 也生效）：
				// 子孙部分勾选→半选；池化实例的 Indeterminate 是上次运行残留。
				if !t.CheckStrictly && hasKids {
					total, on := 0, 0
					var walk func(ns []TreeNode)
					walk = func(ns []TreeNode) {
						for _, c := range ns {
							total++
							if t.Checked[c.Key] {
								on++
							}
							walk(c.Children)
						}
					}
					walk(n.Children)
					wantInd := on > 0 && on < total
					if cb.Indeterminate != wantInd {
						cb.Indeterminate = wantInd
						changed = true
					}
				}
				if changed {
					// 池化 Checkbox 子槽位同实例缓存：属性外部同步后必须标脏，
					// 否则 disabled 树内复选框仍可点、勾选态不刷新。
					cb.MarkDirty()
				}
				cbn := ctx.Build(cb)
				cbn.SetPositionKeepSize(true)
				cbn.SetStackPosition(geom.Pt(float32(depth)*t.Indent+2+pl.Size.W+4, (t.RowH-16)/2))
				row.Add(cbn)
			}

			ll := text.LayoutText(n.Label, ui.FontOf(th, th.Font.SizeBase), text.Options{})
			fg := th.Color.Text
			rowIsSelected := n.Key == t.Selected || t.SelectedSet[n.Key]
			if t.Disabled {
				fg = th.Color.TextDisabled
			} else if rowIsSelected {
				fg = th.Color.Primary
				row.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.Selection)})
			} else if n.Key == t.hoverKey {
				// 悬停高亮（antd Tree node hover = colorBgContainer 浅灰底）。
				row.SetBox(scene.BoxSpec{Fill: scene.Solid(th.Color.FillHover)})
			}
			lt := scene.Text(scene.TextSpec{Src: n.Label, Layout: ll, Color: fg})
			lt.SetMargin(geom.InLTRB(0, (t.RowH-ll.Size.H)/2, 0, 0))
			row.Add(lt)

			// 所有树行都可交互（antd Tree 节点恒可点：点击选中/展开）。
			// 此前条件含 `t.OnSelect != nil`，导致未注册回调时**叶子节点
			// 无命中**——看起来"子节点点不了"（实测 app 商品树）。
			if ctx.Input != nil {
				row.SetHit(scene.HitSpec{Behavior: scene.HitOpaque, Label: "tree-node", Cursor: scene.CursorPointer, Disabled: t.Disabled})
				key, kids := n.Key, hasKids
				loadableKey, loadableRow := n.Key, loadable
				onTap := func(geom.Point) {
					if t.Disabled {
						return
					}
					if kids {
						t.Toggle(key)
					} else if loadableRow {
						// 首次展开可加载节点：展开态置位+触发 LoadData。
						if !t.Expanded[loadableKey] {
							t.Expanded[loadableKey] = true
						}
						t.triggerLoad(loadableKey)
						if t.OnToggle != nil {
							t.OnToggle(loadableKey, true)
						}
					}
					// 选中态与回调解耦：OnSelect 为 nil 时点击节点仍默认选中
					// （antd 点击节点即选中，不依赖调用方是否监听）。
					if t.Selected != key {
						t.Selected = key
						t.MarkDirty()
					}
					if t.OnSelect != nil {
						t.OnSelect(key)
					}
				}
				rowIsSelected := n.Key == t.Selected || t.SelectedSet[n.Key]
				// 悬停高亮（antd Tree node hover = colorBgContainer 浅灰底）：
				// 状态驱动，选中行不叠 hover；指针进出只刷新本组件 Slot。
				addHover := func(h input.Handler) input.Handler {
					if !rowIsSelected && !t.Disabled {
						rkey := n.Key
						h.Enter = func(*input.PointerEvent) {
							if t.hoverKey != rkey {
								t.hoverKey = rkey
								ctx.RefreshSlot()
							}
						}
						h.Leave = func(*input.PointerEvent) {
							if t.hoverKey == rkey {
								t.hoverKey = ""
								ctx.RefreshSlot()
							}
						}
					}
					return h
				}
				if t.TapDownExec {
					// 浮层内嵌：tap 配对不可靠，down 即执行。
					ctx.Input.Set(row, addHover(input.Handler{Pointer: func(ev *input.PointerEvent) bool {
						if !ev.Down() {
							return false
						}
						onTap(geom.Point{})
						return true
					}}))
				} else {
					g := &ui.GestureDetector{OnTap: onTap}
					t.taps = append(t.taps, g)
					ctx.Input.Set(row, addHover(g.Handler()))
				}
			}
			col.Add(row)
			if hasKids && t.Expanded[n.Key] {
				addNodes(n.Children, depth+1)
			}
		}
	}
	addNodes(t.Nodes, 0)
	t.node = col
	return col
}
