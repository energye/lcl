package render

import "github.com/energye/lcl/wg/geom"

// 子树录制复用（dirty-subtree picture cache）的底层支持：
//
//   - Mark 在录制流中打点；Snapshot 把 since 之后的一段指令**独立分量**
//     成冻结副本（side table 按引用收集），供跨帧缓存；
//   - 复用时由 composite 直接把冻结副本挂成扁平 Picture 层（零拷贝插入）。
//
// 前提（调用方保证，composite 侧）：缓存段内不得发生录制流切分
//（Picture 分段），且插入点的矩阵与裁剪与缓存时完全一致——指令里的
// 矩阵是绝对矩阵、文字原点已设备化，上下文不同必须重录。

// Mark 返回当前录制位置（指令条数），与 Snapshot 配对使用。
func (r *Recorder) Mark() int { return r.dl.Len() }

// Snapshot 把第 since 条起的指令截成一份独立冻结的 DisplayList。
//
// 与 OffsetBy/ScaleAlpha 的"视图"不同，这里会建立新的 side table：
// 副本可长期持有（缓存），不受源录制器 Reset/后续追加影响。Path/Image
// 按引用共享（不可变对象）；Paint/TextItem 是值拷贝。
func (r *Recorder) Snapshot(since int) *DisplayList {
	if since < 0 {
		since = 0
	}
	if since >= r.dl.Len() {
		return nil
	}
	src := r.dl.cmds[since:]
	out := NewDisplayList(len(src) + 1)
	// 环境 scissor：缓存图片脱段播放时没有祖先裁剪，必须把进入点的设备
	// 裁剪作为首条指令一并快照（等价 closePicture 的分段重放；缺了它
	// 子树会画出祖先视口，滚动 blit 的"祖先裁剪外被改写"即此因）。
	if r.clipValid && !r.clip.IsEmpty() {
		out.append(Command{Op: OpClipRect, Rect: r.clip, Matrix: geom.Identity, Path: -1, Paint: -1, Text: -1, Image: -1})
	}
	paths := make(map[int32]int32, 8)
	paints := make(map[int32]int32, 8)
	texts := make(map[int32]int32, 8)
	images := make(map[int32]int32, 4)
	for _, c := range src {
		n := c
		if c.Path >= 0 {
			idx, ok := paths[c.Path]
			if !ok {
				idx = int32(len(out.paths))
				paths[c.Path] = idx
				out.paths = append(out.paths, r.dl.paths[c.Path])
			}
			n.Path = idx
		}
		if c.Paint >= 0 {
			idx, ok := paints[c.Paint]
			if !ok {
				idx = int32(len(out.paints))
				paints[c.Paint] = idx
				out.paints = append(out.paints, r.dl.paints[c.Paint])
			}
			n.Paint = idx
		}
		if c.Text >= 0 {
			idx, ok := texts[c.Text]
			if !ok {
				idx = int32(len(out.texts))
				texts[c.Text] = idx
				out.texts = append(out.texts, r.dl.texts[c.Text])
			}
			n.Text = idx
		}
		if c.Image >= 0 {
			idx, ok := images[c.Image]
			if !ok {
				idx = int32(len(out.images))
				images[c.Image] = idx
				out.images = append(out.images, r.dl.images[c.Image])
			}
			n.Image = idx
		}
		if n.Op == OpDrawText {
			// hasText 必须按**本段**内容重建：源列表的 hasText 属于全量流，
			// 只含形状的段若继承 true 会让文字阶段白跑；反之含文字的段漏设
			// 会静默跳绘（textdraw 以 HasText 为门，曾致 TextArea 行文字丢失）。
			out.hasText = true
		}
		out.append(n)
	}
	return out.Freeze()
}
