# Anchor 对齐 · 已知问题登记

> 创建于 2026-12-06（T0）。本轮发现的问题随轮修复并在此登记；当前无 OPEN。

## OPEN

（暂无）

## CLOSED

- ~~ANCHOR-HIT-NONE~~：标题只设 Label 未设 HitOpaque → 真窗审计点击全部
  落空（未命中）。修复：`Behavior: scene.HitOpaque`；单测点击路径恢复。
- ~~ANCHOR-BTN-HIT-OVERWRITE~~：示例按钮/滚动根用 `SetHit` 覆盖，抹掉
  Button/Scroll 的 HitOpaque 与处理语义 → 改用 `SetHitLabel`。
- ~~ANCHOR-ANIM-CLAIM~~：动画声明未在每轮 Build 续声明，`pruneClaims`
  清掉 60Hz 声明（动画停摆）。修复：Build 中同步声明当前 animating。
- ~~ANCHOR-REBUILD-MEMO~~：重建换代后 `lastRailH/lastInk/lastLineW` 沿用旧值，
  新轨/ink 停在 0。修复：三处 Build 重置备忘。
- ~~ANCHOR-INK-WIDTH~~：垂直 ink 误用标题宽（282px）。修复：固定 2×22。
- ~~ANCHOR-STATUS-LAG~~：宿主状态文案在 Anchor.Build 前构建，getCurrentAnchor
  显示值晚一帧。修复：示例先构建容器/锚点，再生成状态文本。
- ~~ANCHOR-ANIM-END-REBUILD~~：动画结束不重建，容器 offset 文案停在点击时值。
  修复：动画落终值后 MarkDirty 一次。
- ~~AUDIT-BTN-DUP-TEXT~~：两个 demo 的“回顶”按钮同名，审计点错 demo。
  修复：按钮文案全局唯一（嵌套回顶/嵌套滚到 300）。
- ~~AUDIT-TEXT-NO-ACTUAL~~：文本断言失败只报期望。修复：详情追加实际文本
  （诊断增强，不放宽断言）。
- ~~AUDIT-INNERSCROLL-NESTED~~：innerScroll 断言 target 为容器根时，walk 取到
  最后一个内嵌 Scroll（横向锚条）。修复：spec 用区块节点定位最近祖先 Scroll。
- ~~AUDIT-TEXT-TRUNCATE~~：`nodeTextContains` 误用诊断截断（120 字符）导致长
  文本断言漏匹配（app/textarea 窗 FAIL）。修复：断言用全量文本，详情才截断；
  四窗复跑 failed=0，第二轮全量门禁 110/110。
- ~~GATE-FLAKE-TEXTAREA-PERF~~：`TestTextAreaPerfKeyLatency` 在包级并行下
  偶发 P99 毛刺（40.8ms>32ms；空闲 5×≈1ms）。非 Anchor 路径；第二轮全量
  gate PASS。既有基建观察（性能断言未加 gateprobe）已记录在 progress T9。
