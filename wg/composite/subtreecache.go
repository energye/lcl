package composite

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/render"
	"github.com/energye/lcl/wg/scene"
)

// SubtreeCache 是跨帧的**子树录制复用缓存**（dirty-subtree picture cache）。
//
// 背景：composite.Build 每脏帧整树回放（~1500 节点页 ≈3ms/帧@60Hz），
// 动画帧往往只有一个图标节点变化，与面积无关的成本成为稳态 CPU 主项。
//
// 机制：构建前一趟便宜的哈希遍历得到每个子树的 (hash,节点数,是否含层
// 节点)；录制趟里，对"无层、规模≥minReuseNodes、内容哈希与帧上下文
// （进入时的绝对矩阵+裁剪）匹配"的子树直接追加缓存指令、跳过重录；
// 未命中的子树正常录制并在出口处切出快照回存。
//
// 正确性前提（由帧上下文守卫）：指令携带绝对矩阵/设备化文字原点，只有
// 进入点矩阵与裁剪完全一致时复用才成立；布局/滚动/结构变化都会让上下文
// 或哈希失配而自动重录。像素等价由 ON/OFF oracle 门禁守护。
type SubtreeCache struct {
	entries map[uint64]*subtreeEntry
	epoch   int
	memCmds int
	maxCmds int

	// infos 是预遍历摘要表的跨帧复用存储（按 epoch 失效）：大页（数万节点）
	// 每帧新建 map 的分配/清零/GC 扫描是动画与局部重建帧的显著成本。
	infos map[*scene.Node]nodeInfo

	// 本次构建的统计（每帧重置）。
	hits, reusedCmds, stores int
}

type subtreeEntry struct {
	hash   uint64
	matrix geom.Matrix
	clip   geom.Rect
	clipOK bool
	list   *render.DisplayList
	cmds   int
	epoch  int
}

// nodeInfo 是预遍历产出的子树摘要。
type nodeInfo struct {
	hash     uint64
	count    int
	hasLayer bool
	// hasReuseChild 表示直接子节点中存在"可复用单元"（无层且规模≥
	// MinReuseNodes）。这类父级**不可缓存**：子级命中会在父级录制流里
	// 插入 Picture 分段，父级的单段快照无法表示跨段子树。
	hasReuseChild bool
	epoch         uint64 // 最近一次预遍历的帧代号（复用表失效判定）
}

// MinReuseNodes 是参与缓存的子树规模下限（叶子不值得切快照）。
const MinReuseNodes = 8

// maxCacheCmds 是缓存指令总量上限（超限时整表清空重填，限制内存）。
const maxCacheCmds = 1 << 18

// NewSubtreeCache 创建空缓存（Container 级持有，跨帧复用）。
func NewSubtreeCache() *SubtreeCache {
	return &SubtreeCache{maxCmds: maxCacheCmds}
}

// Reset 清空缓存（结构换树/尺寸重建时调用；节点 id 已全换，旧条目必失效）。
func (c *SubtreeCache) Reset() {
	c.entries = nil
	c.memCmds = 0
}

// Stats 返回本次构建的复用统计：命中子树数、复用指令数、回存子树数。
func (c *SubtreeCache) Stats() (hits, reusedCmds, stores int) { return c.hits, c.reusedCmds, c.stores }

// reusedStats 供 tree 构建收尾取统计（子树数=命中次数）。
func (c *SubtreeCache) reusedStats() (subtrees, cmds int) { return c.hits, c.reusedCmds }

func (c *SubtreeCache) begin() {
	c.epoch++
	c.hits, c.reusedCmds, c.stores = 0, 0, 0
}

// end 淘汰本帧未被触达的旧条目（跨树残留/结构变化后的死条目）。
func (c *SubtreeCache) end() {
	if len(c.entries) > 0 {
		for id, e := range c.entries {
			if e.epoch != c.epoch {
				c.memCmds -= e.cmds
				delete(c.entries, id)
			}
		}
	}
	if len(c.infos) > 0 {
		ep := uint64(c.epoch)
		for n, info := range c.infos {
			if info.epoch != ep {
				delete(c.infos, n)
			}
		}
	}
}

// get 尝试命中：节点 id + 内容哈希 + 帧上下文全部匹配才复用。
func (c *SubtreeCache) get(id uint64, hash uint64, m geom.Matrix, clip geom.Rect, clipOK bool) *subtreeEntry {
	e := c.entries[id]
	if e == nil || e.hash != hash || e.matrix != m || e.clipOK != clipOK {
		return nil
	}
	if clipOK && e.clip != clip {
		return nil
	}
	e.epoch = c.epoch
	c.hits++
	c.reusedCmds += e.cmds
	return e
}

// put 回存子树快照（nil/空快照不存）。
func (c *SubtreeCache) put(id uint64, hash uint64, m geom.Matrix, clip geom.Rect, clipOK bool, list *render.DisplayList) {
	if list == nil || list.Len() == 0 {
		return
	}
	if c.entries == nil {
		c.entries = map[uint64]*subtreeEntry{}
	}
	if old := c.entries[id]; old != nil {
		c.memCmds -= old.cmds
	}
	cmds := list.Len()
	if c.memCmds+cmds > c.maxCmds {
		// 容量上限：整表清空重填（大页场景下保持有界内存；下一帧重建）。
		c.entries = map[uint64]*subtreeEntry{}
		c.memCmds = 0
	}
	c.entries[id] = &subtreeEntry{
		hash: hash, matrix: m, clip: clip, clipOK: clipOK,
		list: list, cmds: cmds, epoch: c.epoch,
	}
	c.memCmds += cmds
	c.stores++
}

// gather 是构建前的便宜哈希遍历：只算帧签名与结构摘要，不录制。
//
// 哈希口径与录制趟一致（hashNode(id,signature) 逐子树 mix）；含层节点
// 的子树标记 hasLayer 并**不参与复用**（层内容有自己的缓存/边界语义，
// 且边界内容哈希在录制期才可知）。
//
// layerDepth 与 builder.bctx.depth 同口径：**层嵌套深度**，只有真正
// 开层的节点才让子级 +1（不是节点树深度）。两侧必须一致——若按节点
// 深度判 `depth < maxDepth`，节点树里 ≥8 层的带阴影节点会被漏判
// hasLayer=false，父级被错误当作"无层子树"缓存；而录制趟按层深度仍
// 会为它开层（boundary 内部 closePicture→Restart 换表），快照截残，
// 重放时整段文字丢失（doc 页头 Segmented 选中项阴影在节点树第 8 层
// 即此形态；2026-12-13 真窗复现"开日期面板后页头消失"）。
func gather(n *scene.Node, layerDepth int, maxDepth int, out map[*scene.Node]nodeInfo) nodeInfo {
	return gatherEpoch(n, layerDepth, maxDepth, out, 0)
}

func gatherEpoch(n *scene.Node, layerDepth int, maxDepth int, out map[*scene.Node]nodeInfo, epoch uint64) nodeInfo {
	if n == nil {
		return nodeInfo{}
	}
	h := hashNode(n)
	info := nodeInfo{count: 1, epoch: epoch}
	reason := gatherReason(n)
	opened := reason != ReasonNone && layerDepth < maxDepth
	if opened {
		info.hasLayer = true
	}
	childDepth := layerDepth
	if opened {
		childDepth++
	}
	for _, ch := range n.Children() {
		ci := gatherEpoch(ch, childDepth, maxDepth, out, epoch)
		h = mix64(h, ci.hash)
		info.count += ci.count
		info.hasLayer = info.hasLayer || ci.hasLayer
		if !ci.hasLayer && ci.count >= MinReuseNodes {
			info.hasReuseChild = true
		}
	}
	info.hash = h
	out[n] = info
	return info
}

// gatherReason 是 reasonOf 的无状态版本（供预遍历使用；判定口径必须与
// builder.reasonOf 双侧同改）。
func gatherReason(n *scene.Node) Reason {
	if !n.NeedsLayer() {
		return ReasonNone
	}
	if e := n.Effect(); e != nil && (e.BlurSigma > 0 || e.GlowRadius > 0 || e.Shadow != nil) {
		return ReasonFilter
	}
	if bs := n.Box(); bs != nil && bs.Shadow != nil && bs.Shadow.Blur > 0 && bs.Shadow.Color.A > 0 {
		return ReasonFilter
	}
	if n.Kind() == scene.KindSurface {
		return ReasonSurface
	}
	if n.Opacity() < 1 {
		return ReasonOpacity
	}
	if spec := n.Clip(); spec != nil && (spec.Path != nil || spec.Radius > 0) {
		return ReasonClip
	}
	if n.RepaintBoundary() {
		return ReasonRepaintBoundary
	}
	return ReasonNone
}
