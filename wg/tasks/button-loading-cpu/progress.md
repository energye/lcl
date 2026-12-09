# Button loading 旋转动画帧成本 · 进度

## 2026-12-09 · 定位与修复（T0–T2 完成）

- 反馈：button 示例窗静止 CPU ~11%（8 核 ≈0.84 核）；loading 按钮滚出
  视口后占用不变。
- 根因（源码 + 真窗实测）：Button loading 声明 `SetAnimatingClaim` 粗通道
  → 容器 animLegacy：每帧 `scene.MarkNeedsPaint()`（整窗）+ `comp.
  SetRasterCache(false)`（**关层缓存**）→ 60Hz 全窗重录 + 全窗重光栅；
  成本随视口面积线性，与图标是否可见无关（图标仅 14×14）。
  基线实测：10.5% 机器 CPU（0.11→6.72 CPU-seconds/8s 前）。
- 修复（成熟语义：Ticker/repaint-boundary 同构；Wave 已验证通道）：
  最终形态（经 anim-scope-sweep 收敛）：**旋转动画由 Icon 自持**——
  `Icon{Spin}` 在 Build 内登记节点级 Ticker（逐帧只标图标节点脏、
  `ClipRectInRoot` 空即跳过、旧宿主粗通道兜底），Button 不再声明任何
  动画通道（自定义 LoadingIcon 是否旋转由其 Spin 决定，antd 同语义）。
  中间版本曾用 Button 持 ticker，owner 与 Wave 共用 b 互相注销（连带
  复现并修复 TestWaveTickerLifecycle 与 wave-ripple 审计回归），最终
  形态下该冲突天然消除（详见 anim-scope-sweep）。
- 数值（修复后实测）：
  - 真窗稳态 CPU：10.5% → **0.1%**（0.06 CPU-seconds/8s，≈0 核）
  - 可见 loading 动画帧：伤害 **256 px²**（图标 14×14=196，≤1.5× 包围盒），
    帧 P95 ≈0.4–0.5ms（原整窗 ~14ms/帧）
  - 滚出视口：10 帧动画 tick **0 帧呈现**（零伤害）
  - button 真窗审计 pages=12 failed=0（wave-ripple 恢复通过）；
    `go test ./wg/widgets ./wg` 全绿；既有 button100 探针 spinP95≈2ms
- 探针：`button-loading-anim`（gateprobe，覆盖 button.go/container.go/
  ui.widget.go 与用例文件；阈值写死：伤害≤图标 1.5×、滚出视口零呈现）。
- 遗留（同机制其它稳态用户，建议另案同法迁移 Ticker 节点级）：
  `Skeleton.Animated`（呼吸动画，多节点块）、`Spin`（单环）、
  anchor/nav 过渡（短时动画，粗通道成本可接受）。
