package render

import (
	"github.com/energye/lcl/wg/geom"
	"github.com/energye/lcl/wg/text"
)

// recState 是 Save/Restore 保存的状态。
type recState struct {
	matrix    geom.Matrix
	clip      geom.Rect
	clipValid bool
}

// Recorder 把 Canvas 调用录制成 DisplayList。
//
// 三个关键决定：
//  1. **变换在录制期就累积进指令**，光栅期没有矩阵栈。好处是单条指令可独立
//     重放（缓存、命中、局部重绘都要这个），代价是 Save/Restore 只影响后续录制。
//  2. **路径保持局部坐标**，随指令带绝对矩阵。这样曲线扁平化发生在光栅期，
//     精度按最终缩放到设备空间后决定，不会因为提前变换而在高 DPI 下失真。
//  3. **轴对齐矩形走 FillRect 快速路径**（设备空间矩形），旋转/斜切时自动
//     退化为路径填充——而不是用包围盒近似（那会画错形状）。
type Recorder struct {
	dl *DisplayList

	matrix    geom.Matrix
	stack     []recState
	clip      geom.Rect
	clipValid bool

	// listBase 是当前指令表开头**合成 Save 层**的层数（Restart 分叉时
	// 为重建激活裁剪栈而补写）。分叉表在冻结前按它补齐 Restore，保证
	// 每条 picture 指令表可以被光栅后端独立回放：后端 Save/Restore 栈
	// 按表复位，表内跨表配对的 Restore 只有靠合成的父级状态才落得回去。
	// 0 = 该表是全新流的首表（录制状态天然平衡，无需合成）。
	listBase int

	// scratch 复用一条路径，避免 FillOval/DrawArc 每次分配。
	scratch *Path
	// tolerance 是扁平化容差（DIP）。
	tolerance float32
}

// NewRecorder 创建录制器；dl 为 nil 时内部新建。
func NewRecorder(dl *DisplayList) *Recorder {
	if dl == nil {
		dl = NewDisplayList(64)
	}
	r := &Recorder{
		dl:        dl,
		matrix:    geom.Identity,
		tolerance: 0.25,
		scratch:   NewPath(),
	}
	return r
}

// DisplayList 返回正在录制的指令表。
func (r *Recorder) DisplayList() *DisplayList { return r.dl }

// Finish 冻结并返回指令表。
func (r *Recorder) Finish() *DisplayList {
	// 未配对的 Save 要在末尾补齐时不能改指令（会破坏已录制内容语义），
	// 这里只清空栈：多余的 Save 不会影响后续重放（裁剪在重放期自会展开）。
	r.stack = r.stack[:0]
	r.matrix = geom.Identity
	r.clip, r.clipValid = geom.ZeroRect, false
	r.listBase = 0
	return r.dl.Freeze()
}

// Reset 复用指令表继续录制（version 递增）。
func (r *Recorder) Reset() {
	r.dl.Reset()
	r.stack = r.stack[:0]
	r.matrix = geom.Identity
	r.clip, r.clipValid = geom.ZeroRect, false
	r.listBase = 0
}

// NewRecorderAt 创建录制器并把初始状态设为 (m, clip)，**不产生任何指令**。
//
// 为什么需要它：层树构建时要把一条录制流在层边界处切成两条，新的那条
// 必须从分叉点的矩阵与裁剪继续，否则层内指令整体偏移。用 Concat 设置
// 矩阵会多出一条 OpConcat（虽然当前后端忽略它，但那是实现细节，
// 不能拿来兜底）。
func NewRecorderAt(dl *DisplayList, m geom.Matrix, clip geom.Rect, hasClip bool) *Recorder {
	r := NewRecorder(dl)
	r.matrix = m
	r.clip, r.clipValid = clip, hasClip
	return r
}

// Fork 以当前状态（矩阵、裁剪、Save 深度）开一条新的录制流。
//
// 复制 Save 深度是关键：分叉点常常位于若干层祖先的 Save 之内，
// 缺了栈之后第一个 Restore 就会变成空操作，后续兄弟节点会带着
// 错误矩阵继续录。
func (r *Recorder) Fork(dl *DisplayList) *Recorder {
	nr := NewRecorderAt(dl, r.matrix, r.clip, r.clipValid)
	if len(r.stack) > 0 {
		nr.stack = append(make([]recState, 0, len(r.stack)), r.stack...)
	}
	return nr
}

// Restart 交出已录内容并**原地**从同一状态继续录制，返回冻结后的指令表。
//
// 与"Finish 再新建"的区别只有一点，但那一点是致命的：Finish 会清空
// 矩阵/裁剪/Save 栈，之后新建的录制器等于从零开始，Restore 就配不上对。
// 层树切分录制流时（父层 picture 关闭、插入子层、再开新 picture）
// 走的就是这条路径，所以需要"交出内容但保留状态"这一原子操作。
//
// 当前指令表为空时返回 (nil, false)，调用方据此跳过空 picture 层。
//
// 每次分叉都会把**新表**做成"自平衡"：表头补写合成 Save + 设备裁剪重建
// 当前激活的裁剪栈（祖先 Save 状态逐级 + 当前裁剪），表尾在下一次分叉/
// 结束时按同一层数补写 Restore。原因是 picture 指令表在光栅期是**独立
// 回放**的：后端 Save/Restore 栈按表复位，若分叉点位于 Save 作用域内而
// 表内后续 Restore 对应的 Save 在上一张表里，Restore 会配不上对——旧
// 裁剪一直生效，把兄弟内容（如滚动条）裁掉。合成父级状态后，表内每个
// 真实 Restore 都能落回正确的父级裁剪。
func (r *Recorder) Restart() (*DisplayList, bool) {
	if r.dl.Len() == 0 {
		return nil, false
	}
	// 收口当前表：还原表头合成层（数量 = 当前 Save 深度 + 当前裁剪层）；
	// 首表（listBase=0）也要把分叉时仍打开的 Save 补齐，让**每张表都以
	// 平衡的 Save/Restore 栈收尾**——播放器按表复位，表自含是唯一不变量。
	closers := len(r.stack)
	if r.listBase > 0 {
		closers++
	}
	for i := 0; i < closers; i++ {
		r.dl.append(Command{Op: OpRestore, Matrix: r.matrix, Path: -1, Paint: -1, Text: -1, Image: -1})
	}
	m, clip, hasClip := r.matrix, r.clip, r.clipValid
	stack := r.stack[:len(r.stack):len(r.stack)]
	frozen := r.dl.Freeze()
	// 新表容量按已交出表的实际指令数，而不是其增长后的 cap：动画帧
	// 每帧会多次 Restart 分段（子树缓存命中/层边界），用 cap 会让每段
	// 都继承上一段放大后的容量（实测单帧 600KB+ 垃圾、GC 占 30%）。
	r.dl = NewDisplayList(len(frozen.cmds))
	r.matrix, r.clip, r.clipValid = m, clip, hasClip
	r.stack = stack
	// 新表表头：逐级重建祖先裁剪状态，再叠当前裁剪。
	// Save 在重放期只压栈（不动裁剪），随后 ClipRectDevice 与父级求交；
	// 由于每级状态本身已是"与父级求交后的结果"，重放出的 cur 与录制期一致。
	r.listBase = len(r.stack) + 1
	for _, st := range r.stack {
		r.dl.append(Command{Op: OpSave, Matrix: r.matrix, Path: -1, Paint: -1, Text: -1, Image: -1})
		if st.clipValid {
			r.dl.append(Command{Op: OpClipRect, Rect: st.clip, Matrix: geom.Identity, Path: -1, Paint: -1, Text: -1, Image: -1})
		}
	}
	r.dl.append(Command{Op: OpSave, Matrix: r.matrix, Path: -1, Paint: -1, Text: -1, Image: -1})
	if r.clipValid {
		r.dl.append(Command{Op: OpClipRect, Rect: r.clip, Matrix: geom.Identity, Path: -1, Paint: -1, Text: -1, Image: -1})
	}
	return frozen, true
}

// Rebase 把当前矩阵的平移分量并进裁剪后清零，返回被清零的**设备原点**。
//
// 这是"层局部坐标"的开关：进入一个合成层时调用，之后录进该层的指令
// 原点是层自己的 (0,0)。带来两个直接好处：
//   - 层内容签名与"层在屏幕上的位置"解耦，滚动/拖拽整层移动时缓存照样命中；
//   - 离屏缓冲只需层自身尺寸，不需要把屏幕坐标搬来搬去。
//
// 旋转/缩放分量保留：层空间是"节点自己的空间"，斜着的内容进去还是斜的。
func (r *Recorder) Rebase() geom.Point {
	origin := geom.Pt(r.matrix.E, r.matrix.F)
	r.matrix.E, r.matrix.F = 0, 0
	if r.clipValid {
		r.clip = r.clip.Offset(-origin.X, -origin.Y)
	}
	return origin
}

// Tolerance 设置扁平化容差（DIP）。
func (r *Recorder) Tolerance(v float32) { r.tolerance = v }

// Matrix 返回当前累积矩阵。
func (r *Recorder) Matrix() geom.Matrix { return r.matrix }

// Clip 返回当前设备空间裁剪；第二返回值为 false 表示无裁剪。
func (r *Recorder) Clip() (geom.Rect, bool) { return r.clip, r.clipValid }

// ── Canvas 实现 ─────────────────────────────────────────────────────

// Save 压栈。
func (r *Recorder) Save() {
	r.stack = append(r.stack, recState{matrix: r.matrix, clip: r.clip, clipValid: r.clipValid})
	r.dl.append(Command{Op: OpSave, Matrix: r.matrix, Path: -1, Paint: -1, Text: -1, Image: -1})
}

// Restore 出栈。空栈时忽略，避免一个组件的多余 Restore 破坏整帧。
func (r *Recorder) Restore() {
	if len(r.stack) == 0 {
		return
	}
	st := r.stack[len(r.stack)-1]
	r.stack = r.stack[:len(r.stack)-1]
	r.matrix = st.matrix
	r.clip, r.clipValid = st.clip, st.clipValid
	r.dl.append(Command{Op: OpRestore, Matrix: r.matrix, Path: -1, Paint: -1, Text: -1, Image: -1})
}

// Translate 平移。
func (r *Recorder) Translate(dx, dy float32) { r.Concat(geom.Translate(dx, dy)) }

// Scale 缩放。
func (r *Recorder) Scale(sx, sy float32) { r.Concat(geom.Scale(sx, sy)) }

// Rotate 旋转。
func (r *Recorder) Rotate(rad float32) { r.Concat(geom.Rotate(rad)) }

// Concat 左乘变换。
func (r *Recorder) Concat(m geom.Matrix) {
	r.matrix = r.matrix.Concat(m)
	r.dl.append(Command{Op: OpConcat, Matrix: r.matrix, Path: -1, Paint: -1, Text: -1, Image: -1})
}

// ClipRect 与当前裁剪求交。
func (r *Recorder) ClipRect(rc geom.Rect) {
	dev := r.matrix.MapRectSubpixel(rc)
	if r.clipValid {
		dev = dev.Intersect(r.clip)
	}
	r.clip, r.clipValid = dev, true
	r.dl.append(Command{Op: OpClipRect, Rect: dev, Matrix: r.matrix, Path: -1, Paint: -1, Text: -1, Image: -1})
}

// ClipRectDevice 以设备空间矩形直接设置裁剪，不经过当前矩阵映射。
//
// closePicture 分裂指令流时用它重放 scissor：clip 状态本就是设备空间
// （记录时的矩阵已经并进 Rect），若走 ClipRect 会被当前矩阵二次平移——
// 分裂点落在已平移的节点坐标系里时（如滤镜层边界），重放出的裁剪会
// 整体错位，把流内后续内容裁没（thumb 顶部丢失即此因）。
func (r *Recorder) ClipRectDevice(dev geom.Rect) {
	r.clip, r.clipValid = dev, true
	r.dl.append(Command{Op: OpClipRect, Rect: dev, Matrix: geom.Identity, Path: -1, Paint: -1, Text: -1, Image: -1})
}

// ClipRRect 按圆角矩形裁剪（等价 CSS overflow:hidden + border-radius）。
//
// 轴对齐且等比缩放的矩阵把圆角矩形映射成设备空间圆角矩形，走专用
// OpClipRRect（后端只对裁剪包围盒算覆盖率蒙版）；旋转/斜切/非等比缩放
// 会把圆角变成椭圆或旋转圆角矩形，退化为路径裁剪（精确但更贵）。
func (r *Recorder) ClipRRect(rc geom.Rect, radius float32) {
	if rc.IsEmpty() {
		return
	}
	if radius <= 0.01 {
		r.ClipRect(rc)
		return
	}
	if r.matrix.IsAxisAligned() {
		sx, sy := r.matrix.A, r.matrix.D
		if sx < 0 {
			sx = -sx
		}
		if sy < 0 {
			sy = -sy
		}
		if d := sx - sy; d > -1e-4 && d < 1e-4 {
			dev := r.matrix.MapRectSubpixel(rc)
			// 命令里存**原始**圆角矩形（几何来源）；录制态只维护求交后的
			// 包围盒（后续 ClipRect 的 scissor 用），后端会再按当前 scissor 收。
			scissor := dev
			if r.clipValid {
				scissor = dev.Intersect(r.clip)
			}
			r.clip, r.clipValid = scissor, true
			r.dl.append(Command{Op: OpClipRRect, Rect: dev, Radius: radius * sx,
				Matrix: geom.Identity, Path: -1, Paint: -1, Text: -1, Image: -1})
			return
		}
	}
	r.ClipPath(NewPath().AddRRect(rc, radius))
}

// ClipPath 按路径裁剪。
//
// 指令同时携带路径与设备空间包围盒：包围盒先收 scissor（省像素），
// 路径由后端做精确蒙版。早期只记包围盒并计 degraded，异形裁剪会画出去。
func (r *Recorder) ClipPath(p *Path) {
	if p == nil || p.IsEmpty() {
		return
	}
	dev := r.matrix.MapRectSubpixel(p.Bounds())
	if r.clipValid {
		dev = dev.Intersect(r.clip)
	}
	r.clip, r.clipValid = dev, true
	r.dl.paths = append(r.dl.paths, p)
	r.dl.append(Command{Op: OpClipPath, Rect: dev, Matrix: r.matrix,
		Path: int32(len(r.dl.paths) - 1), Paint: -1, Text: -1, Image: -1})
}

// FillRect 填充矩形。旋转/斜切时退化为路径填充，保证形状正确。
func (r *Recorder) FillRect(rc geom.Rect, paint Paint) {
	if rc.IsEmpty() {
		return
	}
	if r.matrix.IsAxisAligned() {
		dev := r.matrix.MapRectSubpixel(rc)
		if !r.visible(dev) {
			return
		}
		r.dl.append(Command{Op: OpFillRect, Rect: dev, Matrix: r.matrix, Paint: r.addPaint(paint), Path: -1, Text: -1, Image: -1})
		return
	}
	r.scratch.Reset().AddRect(rc)
	r.FillPath(r.scratch, paint)
}

// FillRRect 填充圆角矩形。
func (r *Recorder) FillRRect(rc geom.Rect, radius float32, paint Paint) {
	if rc.IsEmpty() {
		return
	}
	r.scratch.Reset().AddRRect(rc, radius)
	r.FillPath(r.scratch, paint)
}

// FillOval 填充椭圆。
func (r *Recorder) FillOval(rc geom.Rect, paint Paint) {
	if rc.IsEmpty() {
		return
	}
	r.scratch.Reset().AddOval(rc)
	r.FillPath(r.scratch, paint)
}

// DrawLine 画线。线条按描边语义处理，忽略 paint.Style。
func (r *Recorder) DrawLine(x0, y0, x1, y1 float32, paint Paint) {
	if x0 == x1 && y0 == y1 {
		return
	}
	r.scratch.Reset().MoveTo(x0, y0).LineTo(x1, y1)
	paint.Style = StyleStroke
	r.StrokePath(r.scratch, paint)
}

// DrawArc 画圆弧。填充时闭合为弓形。
func (r *Recorder) DrawArc(rc geom.Rect, start, sweep float32, paint Paint) {
	if rc.IsEmpty() || sweep == 0 {
		return
	}
	r.scratch.Reset().AddArc(rc, start, sweep)
	if paint.Style == StyleFill {
		r.scratch.Close()
		r.FillPath(r.scratch, paint)
		return
	}
	r.StrokePath(r.scratch, paint)
}

// FillPath 填充路径。
func (r *Recorder) FillPath(p *Path, paint Paint) {
	if p == nil || p.IsEmpty() {
		return
	}
	dev := r.matrix.MapRectSubpixel(p.Bounds())
	if !r.visible(dev) {
		return
	}
	r.dl.paths = append(r.dl.paths, p.Clone())
	r.dl.append(Command{
		Op: OpFillPath, Rect: dev, Matrix: r.matrix,
		Path: int32(len(r.dl.paths) - 1), Paint: r.addPaint(paint), Text: -1, Image: -1,
	})
}

// StrokePath 描边路径。
func (r *Recorder) StrokePath(p *Path, paint Paint) {
	if p == nil || p.IsEmpty() {
		return
	}
	w := paint.StrokeWidthOr()
	// 描边包围盒 = 路径包围盒外扩半个线宽（斜接时略小，保守即可）。
	dev := r.matrix.MapRectSubpixel(p.Bounds()).Expand(w * 0.5 * r.matrix.ScaleFactor())
	if !r.visible(dev) {
		return
	}
	paint.Style = StyleStroke
	r.dl.paths = append(r.dl.paths, p.Clone())
	r.dl.append(Command{
		Op: OpStrokePath, Rect: dev, Matrix: r.matrix,
		Path: int32(len(r.dl.paths) - 1), Paint: r.addPaint(paint), Text: -1, Image: -1,
	})
}

// DrawPath 按 Style 分派。
func (r *Recorder) DrawPath(p *Path, paint Paint) {
	if paint.Style == StyleStroke {
		r.StrokePath(p, paint)
		return
	}
	r.FillPath(p, paint)
}

// DrawText 记录文字。origin 为用户空间左上角，此处立即换算为设备空间（C24）。
func (r *Recorder) DrawText(l *text.Layout, origin geom.Point, color geom.Color) {
	if l.Empty() || color.IsTransparent() {
		return
	}
	dev := r.matrix.MapPointSubpixel(origin)
	// 绘制矩形取变换后排版盒的轴对齐包围盒：旋转/斜切时不能再用
	// "宽度×scale"（会把墨迹裁在包围盒外）。高度取 PaintHeight
	// （行盒 ∪ 末行字形单元），与 CSS/Qt/Flutter 的 overflow 语义一致。
	box := geom.RectXYWH(origin.X, origin.Y, l.Size.W, l.PaintHeight())
	rect := r.matrix.MapRectSubpixel(box)
	if r.clipValid {
		// 文字命令的 Rect 同时是文字通道的裁剪矩形；不在这里与录制期
		// 裁剪求交，ClipRect 之后的文字就会溢出裁剪区。
		rect = rect.Intersect(r.clip)
	}
	if !r.visible(rect) {
		return
	}
	r.dl.texts = append(r.dl.texts, TextItem{Layout: l, Origin: dev, Color: color})
	r.dl.append(Command{
		Op: OpDrawText, Rect: rect, Matrix: r.matrix,
		Path: -1, Paint: -1, Text: int32(len(r.dl.texts) - 1), Image: -1,
	})
	r.dl.hasText = true
}

// DrawImage 记录位图指令。
//
// Rect 记录变换后的轴对齐包围盒（诊断/裁剪/轴对齐快路径用），LocalRect
// 保留本地目标矩形、Matrix 保留完整矩阵，使旋转/翻转/斜切由后端按逆矩阵
// 精确采样（旧实现忽略 Matrix 只按包围盒拉伸，旋转/翻转像素不变）。
func (r *Recorder) DrawImage(img *ImageRef, dst geom.Rect, q ImageQuality) {
	if img == nil || dst.IsEmpty() {
		return
	}
	dev := r.matrix.MapRectSubpixel(dst)
	if !r.visible(dev) {
		return
	}
	r.dl.images = append(r.dl.images, img)
	r.dl.append(Command{
		Op: OpDrawImage, Rect: dev, Matrix: r.matrix, Quality: q, LocalRect: dst,
		Path: -1, Paint: -1, Text: -1, Image: int32(len(r.dl.images) - 1),
	})
}

// BackdropBlur 记录背景模糊指令（CSS backdrop-filter: blur 语义）。
//
// 与位图同约定：Rect 是变换后的设备/DIP 包围盒，Radius/Sigma 按当前
// 矩阵缩放系数折算（设备缩放由 ScaledBackend 再补）；后端在指令流位置
// 对已绘制背景做卷积，因此必须位于本节点自身填充之前。
func (r *Recorder) BackdropBlur(rect geom.Rect, radius, sigma float32) {
	r.BackdropBlurKey(rect, radius, sigma, 0)
}

// BackdropBlurKey 同 BackdropBlur，并带稳定的缓存键（非 0 时后端可在
// 背景/尺寸不变期间复用模糊结果；调用方在背景或尺寸变化时更换键）。
func (r *Recorder) BackdropBlurKey(rect geom.Rect, radius, sigma float32, key uint64) {
	if rect.IsEmpty() || sigma <= 0 {
		return
	}
	dev := r.matrix.MapRectSubpixel(rect)
	if !r.visible(dev) {
		return
	}
	sc := r.matrix.ScaleFactor()
	if sc <= 0 {
		sc = 1
	}
	r.dl.append(Command{
		Op: OpBackdropBlur, Rect: dev, Radius: radius * sc, Blur: sigma * sc, BlurKey: key,
		Matrix: r.matrix, Path: -1, Paint: -1, Text: -1, Image: -1,
	})
}

// ── 内部 ────────────────────────────────────────────────────────────

// addPaint 把画笔放进 side table，返回索引。
//
// 关闭 AA（p.AntiAlias=false）是 A/B 对照用的显式开关，不算能力缺失，
// 因此不计入 degraded——degraded 只统计"这台后端做不到"的指令（C22）。
func (r *Recorder) addPaint(p Paint) int32 {
	r.dl.paints = append(r.dl.paints, p)
	return int32(len(r.dl.paints) - 1)
}

// visible 判定设备矩形是否与当前裁剪相交。
func (r *Recorder) visible(dev geom.Rect) bool {
	if dev.IsEmpty() {
		return false
	}
	if !r.clipValid {
		return true
	}
	return dev.Intersects(r.clip)
}
