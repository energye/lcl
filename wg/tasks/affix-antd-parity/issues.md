# Affix 已知问题登记（统一修复轮）

> 2026-12-06 统一修复轮：blit/伤害/DPI 问题已全部关闭；无 OPEN 项。

## 已关闭（修复轮）

- ~~OPEN-AFFIX-BLIT-SMEAR~~：滚动 blit 搬移固定层像素（拖影）。
  - 修复：`scrollFixed` 标记 + `ScrollFixedRect()`（可见固定内容 PaintBounds
    并集，含 `damageRects`）；纯滚动 blit 后按该矩形无条件重画。
  - 证据：`wg/affix_blit_test.go` 开/关 blit 逐帧逐字节一致（16 下/16 上，
    跨阈值固定与还原）。
- ~~OPEN-AFFIX-BLIT-EXEMPT~~：`PureScrollDelta` 未认识固定层。
  - 修复：`underScrollFixed()` 参与 layoutDirty/selfDirty 豁免（对齐
    scrollBar 契约）。
  - 证据：`scene.TestPureScrollDeltaAllowsFixedLayerDirty`。
- ~~OPEN-AFFIX-DAMAGE-MOVE~~：移动/落点旧像素残留与旧新伤害。
  - 修复：blit 后除原位外，按 blit 位移重画“落点区”（清掉被搬过去的旧
    固定像素）；`ScrollFixedRect` 并入移动伤害。
  - 证据：RED 帧差异 bbox=(0,10)-(149,37)（落点区）清零；
    `scene.TestScrollFixedRectCoversMoveDamage`。
- ~~OPEN-AFFIX-DPI-MATRIX~~：DPI 像素矩阵。
  - 证据：blit oracle 在 Scale 1 / 1.25 / 1.5 三档逐帧一致；Scale=1 断言
    确实出现 blit 小伤害帧（非退化为全量重画对比）。
- ~~AFFIX-HIT-Z / AFFIX-WHEEL-THROUGH~~：固定内容命中优先、滚轮穿透滚动。
- ~~AFFIX-SPEC-REAL~~：spec 真实几何断言（T6）。
- ~~AFFIX-DOC-SCOPE / AFFIX-FIRSTFRAME-PAD~~：doc 作用域与首帧原点（T3）。