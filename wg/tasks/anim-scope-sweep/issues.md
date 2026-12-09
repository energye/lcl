# 动画粗通道通查与迁移 · 问题清单

- OPEN-01（引擎专项）：动画帧残差成本——`composite.Build` 每脏帧整树
  回放（~1500 节点 doc 页 ≈3ms/帧 @60Hz，与动画伤害面积无关），修复后
  spin/skeleton/icon 页真窗稳态 1.5–3%。建议另立引擎任务：层树/子树录制
  复用（动画帧只重录脏子树 + 复用其余 picture），与
  feedback-wg-layer-cache-boundary 的"缓存边界属引擎职责"同源。
- CLOSED-01：Button loading 粗通道（整窗标脏+关缓存 10.5%）→ Icon 自持
  Ticker 节点级（0.1%；按钮可见时按图标矩形伤害）。
- CLOSED-02：Skeleton/Spin/Anchor 粗通道 → Ticker 节点级（9.45–10.74%
  → 2.17–2.49%；anchor 空闲 0）。
- CLOSED-03：Icon{Spin}/Skeleton 元素变体/Switch loading 旋钮"假静态"
  （无驱动）→ 自持 Ticker 真动画（antd 语义补全，icon 0%→2.98%、switch
  0%→1.49%，成本=引擎残差非组件放大）。
- CLOSED-04：审计 `disabled-no-op` 对自驱动动画控件的误判——模板新增
  `of` 排除动画子树（switch loading 用例），其余区域仍零变化断言。
- CLOSED-05：Ticker owner 冲突（Button 曾用自身 b 作 owner 顶掉 Wave
  ticker，致 wave-ripple 审计回归）——loading 动画收敛到 Icon 自持后
  owner 天然隔离。
