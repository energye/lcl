# anim-dirty-subtree-record — 动画帧子树录制复用（dirty-subtree picture cache）

## 背景

anim-scope-sweep 把稳态动画全部收口到节点级 Ticker 后，真窗 CPU 仍有
残差：composite.Build 每脏帧**整树回放**（doc 页 ~1500 节点 ≈3ms/帧@60Hz，
≈6% 单核）。动画帧（spin/skeleton/loading 图标）实际只有一个节点变化，
与动画面积无关的录制成本成为稳态 CPU 主项（sweep 遗留 OPEN-01）。

## 目标

- 脏帧只重录「根→脏节点」路径 + 该路径上的非复用子树；其余子树复用
  上一帧录制的冻结指令表（零拷贝挂成扁平 Picture 层）。
- 像素与整树回放**逐字节一致**（ON/OFF oracle 门禁守护）。
- 复用条件：子树无层节点、规模 ≥8、内容哈希 + 帧上下文（绝对矩阵 +
  环境裁剪）完全匹配；层边界（opacity/clip/filter/boundary）正常录制，
  不参与复用。
- 容量有界：指令总量上限超限整表清空；未触达条目按 epoch 淘汰。

## 结构

- `wg/render/recorder_subtree.go`：`Mark()` / `Snapshot(since)`——把录制
  流的一段切成独立冻结副本（side table 按引用收集；段内重建 hasText；
  首条前置环境 scissor）。
- `wg/composite/subtreecache.go`：`gather()` 预遍历（hashNode + 子混合、
  节点数、hasLayer/hasReuseChild）+ SubtreeCache get/put/begin/end。
- `wg/composite/tree.go`：Build 先在 `gather` 一趟算摘要，录制趟对可复用
  子树命中即 `closePicture() + addPictureLayer(缓存表)`；未命中正常录制
  并在出口 `Snapshot` 回存。守卫矩阵用 **节点自身 offset/transform 之后**
  的 `n.FrameMatrix(当前矩阵)`（滚动子节点 offset 随帧变化）。
- `wg/wg.go` + `wg/container.go`：`Options.DisableSubtreeCache`（A/B 与
  oracle），环境开关 `WG_PIC_CACHE=0`；`frame.Stats` 透出
  ReusedSubtrees/ReusedCmds。

## 步骤

- T0 复现与基线：composite.Build 每帧成本、spin/skeleton 真窗 CPU。
- T1 录制器 Snapshot/Mark（含环境 scissor、hasText 段内重建）。
- T2 预遍历摘要 + 复用守卫（hash + FrameMatrix + clip）。
- T3 命中零拷贝挂层、未命中回存；帧末 epoch 淘汰 + 容量上限。
- T4 A/B 开关与 Stats 透出；scroll-blit / TextArea 残影回归根修。
- T5 gateprobe：ON/OFF 8 帧逐字节 oracle + 复用命中率 + 8 帧合计耗时。
- T6 全量门禁（test/diag 全矩阵/110 窗 audit/交叉编译）与任务收口。

## 验收

- ON/OFF backing 8 帧逐字节 diff=0；命中帧 ≥6/8；基线容器 ReusedCmds=0。
- 大页（~1617 节点）动画 8 帧合计 ≤8ms（实测 3.11ms，均帧 0.39ms），
  且低于基线合计的 0.6（实测 3.11/9.12 ≈ 0.34）。
- 真窗稳态 CPU（复验勘误 2026-12-09）：spin/skeleton/icon =
  1.05/0.93/0.83%（原目标 ≤0.5% 受 60Hz 帧流水线+呈现地板限制不可达，
  记 OPEN-01 另立项；呈现同轮根修 LCL 整位图回灌）。
- 既有 scroll-blit 像素族与 TextArea 残影单测全绿；全量门禁 PASS。
