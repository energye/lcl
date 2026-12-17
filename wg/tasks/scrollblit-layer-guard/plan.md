# scrollblit-layer-guard · 归档计划（2026-12-17 补档）

> 状态：NEW → 本轮补档；门禁早已随纯滚动 blit 契约轮（0c97e7c）与固定层
> 扩展轮实现并提交，卡片为旧格式残项。收口流程：P3 轮全量门禁后
> `task verify` → `task close`（探针已注册，见下）。

## 需求（原文）

滚动节点自身或祖先会开离屏合成层（opacity<1、圆角/路径 Clip、滤镜、Surface、
RepaintBoundary）时禁止 blit，退回整有效视口重绘。

## 实现落点（已提交）

- `wg/container.go` 纯滚动帧路径：`sc.LayerInTree()` 为真（滚动节点自身/祖先
  在离屏层内）→ `Damage().Clear() + Invalidate(damageBleed(有效视口))`，
  即放弃 blit、整有效视口重绘（层内内容由各自离屏缓冲栅格化，根缓冲 blit
  语义不成立）。同一安全闸还覆盖：S≠1（blit 像素量与设备像素不符）、
  位移≥视口（无可复用像素）、非纯滚动帧。
- `scene` 侧 `LayerInTree` 判定与 `PureScrollDelta` 独立拒绝滚动条子树之外
  脏源（contracts/scroll-blit 文档同步）。

## 验证

- `TestScrollBlitDisabledUnderLayerAncestor`（wg/scrollblit_test.go:406）——
  层祖先下 blit 关闭的直接回归。
- `TestScrollBlitHorizontalPixelEqual` / `TestScrollBlitVerticalPixelEqual`
  （wg/scrollblit_test.go）——开/关 blit 全帧 oracle 逐像素等价；
  `moveblit_oracle_test.go`（examples/collapse）多 S 值 oracle。
- 全部在全量门禁 `go test ./wg/...` 内持续执行。
