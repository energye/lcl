# anim-dirty-subtree-record · 进度

## 2026-12-09 · T0–T4 实现与根修

### 机制（最终形态）

- **两趟构建**（`wg/composite/tree.go`）：`gather()` 预遍历一次算出每颗
  子树的 `(hash, count, hasLayer, hasReuseChild)`；录制趟 `walkCached`
  对「无层 ∧ 无复用子 ∧ count≥8 ∧ hash+帧上下文匹配」的子树直接
  `closePicture() + addPictureLayer(缓存 DisplayList)`（零拷贝），否则
  正常录制、出口 `Snapshot` 回存。
- **守卫矩阵**用 `n.FrameMatrix(当前矩阵)`（**节点自身 offset/transform
  之后**）：滚动子节点 offset 每帧变化，用父空间矩阵会把旧位置图误命中。
- **环境 scissor**：`Snapshot` 在段首前置进入点的设备裁剪指令——缓存图
  脱段回放时没有祖先裁剪，滚动 blit「祖先裁剪外被改写」即缺此条。
- **hasText 段内重建**（根修）：Snapshot 必须按**本段**指令重建 hasText，
  不得继承源列表。实测：TextArea 增量帧画 9 指令段（含 3 条 DrawText）却
  因 `hasText=false` 整段跳过文字通道 → 全量重画时首行文字消失、残影
  412 像素（`TestTextAreaCaretAndEditNoGhost` FAIL）。逐段扫描置位后通过。
- **容量/淘汰**：指令总量上限 2^18 超限整表清空；`begin/end` 按 epoch
  淘汰本帧未触达条目。`Options.DisableSubtreeCache`（A/B）与
  `WG_PIC_CACHE=0` 等价；`frame.Stats` 透出 ReusedSubtrees/ReusedCmds。

### 调试过程（如实记录）

- 残影定位链：增量帧 vs 全量 oracle 差异 412px → `WG_PIC_HIT_OFF=1`
  全绿（命中服务是触发条件）；`WG_NORASTER=1` 仍 FAIL（排除层光栅缓存）
  → `WG_DRAW_DEBUG` 显示全量帧只画一个命中 Picture（9 指令、含白底/
  caret/3 条 DrawText），采样像素 (12,12) 在全量帧为纯白 → PaintText 入口
  即返回 → 打印 `dl.HasText()=false`（3 条 text 指令在列表里），定位到
  `Snapshot` 未设置 hasText。修复为按段重建后单测通过。
- 临时诊断开关（WG_PIC_DEBUG/WG_DRAW_DEBUG/WG_TEXT_DEBUG/WG_NORASTER/
  WG_PIC_HIT_OFF）在根修后全部删除，仅保留公共 A/B 开关。

### 数值

- gateprobe `TestProbeSubtreeRecordReuse`（1617 节点 oracle 页）：
  **录制指令数**（负载无关的结构断言）On=587/帧 vs Off=4579/帧
  （16 帧合计 9392 vs 73264，比值 0.13 ≤0.5）；best-of-5 ×16 帧合计
  墙钟 5.0–10.8ms ≤16ms；8→16 帧 backing 逐字节 diff=0；命中 ≥12/16；
  基线容器 ReusedCmds=0。
  （迭代记录：初版用墙钟比值 ≤0.7，门禁尾部负载下 flake——同树摆动
  0.34–0.77；根修后改用录制指令数结构断言 + 绝对墙钟上界，两者互补、
  都负载无关。口径勘误：painted=0 的状态段会被缓存命中但不挂钩，不能
  计入复用口径——RecordedCmds 以"挂树段 Len − 其中复用段 Len"计。）
- 既有回归：`go test ./wg/...` 全绿（含 109 窗 headless gates 348s、
  scroll-blit 像素族、TextArea 残影/滚动/回车套件、textdraw 套件）。

## 2026-12-09 · T5 呈现根因与修复（本轮第二个主项）

真窗复测发现 CPU 只从 2.2–3.0 降到 ~1.4（预期 ≤0.5 未达）。帧日志定位：
FrameOnce 仅 ~0.5ms/帧，但 `paintCost`（WM_PAINT 提交）**1.6–3.2ms/帧**
且与脏区面积无关——LCL TBitmap + LazIntfImage 路径每帧
`LoadFromIntfImage` 做**整张位图回灌**（1080×1100 ≈3.5MB memcpy），
60Hz 下 ≈2% 整机 CPU，是隐藏的稳态主项。

修复（成熟语义：Qt QBackingStore/WinForms 同款）：
`wg/host/present_windows.go` 改**持久 24bpp top-down DIB section + 内存
DC**：主线程只把 staged 脏区行拷入 DIB → GdiFlush → 在 OnPaint 画布
HDC 上 BitBlt（过渡帧 StretchBlt/精确模式 FillRect 同口径）。不绕画布
自取窗口 DC（DWM 重定向表面有间歇失败实证），写入点就是 OnPaint 的
画布 HDC = 标准控件绘制。抽点回读（GetPixel 窗口 DC vs staged）实测
一致；BitBlt 每次 0–0.5ms（中位 ~0.3）。

另：`draw.go` Picture 层加**包围盒剪枝**（段整体与伤害不相交即整层
跳过，按层原点换算）——复用缓存段不再逐指令扫描，动画帧 ops 320→74。

### 真窗稳态 CPU（8 核，1920×1080，同机同窗对测）

| 窗口 | 迁移后（sweep 记录） | 本轮子树复用 | 本轮 + 呈现修复 |
|---|---|---|---|
| spin | 2.17% | 2.22% | **1.05%** |
| skeleton | 2.49% | 2.37% | **0.93%** |
| icon | 2.98% | 2.71% | **0.83%** |
| button（无动画） | 0.10% | 0.12% | 0.10% |

- 残差定性（OPEN-01）：≤0.5% 目标受 **60Hz 帧流水线 + 呈现地板**限制
  不可达（FrameOnce ~0.5ms + GDI/DWM 位块 + 消息/调度 ≈ 0.7–1ms/帧
  ≈ 0.07–0.09 核；8 核机器上 0.5% = 0.04 核 = 0.4ms/帧总预算）。
  进一步压低需降帧率或走 DWM 交换链（合成器路径），另立项。

## 下一步

- 全量门禁（verify/run/close），提交需本轮明确授权。
