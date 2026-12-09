# anim-dirty-subtree-record · 问题账

## OPEN-01（遗留，另立项）：60Hz 帧流水线 + 呈现地板限制稳态 CPU

- 现状：动画页（spin/skeleton/icon）真窗稳态 0.83–1.05%（8 核），
  ≤0.5% 的任务目标不可达。
- 依据：帧内实测 FrameOnce ≈0.5ms + paint BitBlt ≈0.3ms + 调度/呈现
  ≈0.7–1ms/帧；0.5% = 0.04 核 = 0.4ms/帧**总预算**，低于合成+提交地板。
- 进一步路径（需单独立项评估）：降动画帧率（30Hz）、DWM 交换链/合成器
  呈现、或帧内进一步削减 DrawTree 逐-op 成本。这不是本任务范围内的
  子树录制/呈现同步缺陷。

## CLOSED-01：Snapshot 未按段重建 hasText → TextArea 行文字静默丢失

- 现象：TestTextAreaCaretAndEditNoGhost FAIL（412 残影像素；增量帧首行
  文字墨迹在全量重画 oracle 中消失）。
- 根因：复用缓存表的 `Snapshot` 继承全量流的 hasText 语义错误；只含形状
  的段白跑文字阶段，含文字段（3 条 DrawText）却 `HasText=false`，textdraw
  入口即返回，首行整段不绘。
- 修复：Snapshot 按**本段**指令扫描置位 hasText；单测 + 全套 TextArea
  像素套件绿。

## CLOSED-02：缓存图缺环境 scissor → 滚动 blit 祖先裁剪外被改写

- 根因：命中缓存段脱段回放没有祖先裁剪（closePicture 分段会重放 scissor，
  快照不会）。
- 修复：Snapshot 首条前置进入点设备裁剪（ClipRectDevice 等价指令）。

## CLOSED-03：守卫矩阵用了父空间（节点 offset 前）→ 滚动帧误命中旧位置

- 根因：滚动子节点 offset 每帧变化，用进入点矩阵匹配会在滚动帧命中
  上一帧位置的缓存图。
- 修复：守卫用 `n.FrameMatrix(当前矩阵)`（节点自身 offset/transform 之后）。

## CLOSED-04：LCL LazIntfImage 整位图回灌 1.6–3.2ms/帧（呈现同步缺陷）

- 根因：`LoadFromIntfImage` 与脏区无关地同步整张位图（1080×1100 ≈3.5MB），
  60Hz 下 ≈2% 整机 CPU，掩盖了子树复用的收益。
- 修复：持久 24bpp top-down DIB section + 内存 DC，脏区行拷贝 + BitBlt
  （OnPaint 画布 HDC）；GetPixel 抽点回读与 staged 一致。
