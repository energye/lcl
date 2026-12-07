# Anchor 人工对比验收矩阵（2026-12-06 重写）

> 基准：antd 5.29.3 `components/anchor` 源码 + 官方 demo + UMD 计算样式实测。
>
> 状态：`已覆盖`（测试/审计能证明）、`部分`、`缺失`、`错误`、`N/A`。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| F1 | 最近滚动容器绑定 | 已覆盖 | 最近 Scroll 作用域；TestScrollScopeNearestWinsAndRestores、示例容器 demos |
| F2 | 高亮公式（base+bounds、最大 top、无候选清空） | 已覆盖 | TestAnchorInitialAndScrollSync/ThresholdBoundary/TargetOffsetOverridesOffsetTop |
| F3 | 阈值语义（TargetOffset 优先，nil=OffsetTop） | 已覆盖 | 同上 + 示例 targetOffset=24 |
| F4 | 缺失区块跳过 | 已覆盖 | TestAnchorSectionMissingIgnored |
| F5 | 点击真实滚动（终点=区块顶-base） | 已覆盖 | 示例 yAnchor Δ0；TestAnchorClickScrollAnimation |
| F6 | 450ms easeInOutCubic + ReduceMotion | 已覆盖 | 墙钟中点/终点/声明释放；ctx.Motion 直落（TestAnchorClickScrollAnimation） |
| F7 | 动画期暂停高亮同步 | 已覆盖 | 中点滚动不翻转（同上） |
| F8 | onClick 先于滚动、同项不回调仍滚动 | 已覆盖 | TestAnchorClickSameNoChangeButScrolls；示例点击 |
| F9 | GetCurrentAnchor 显示/回调分离 | 已覆盖 | TestAnchorGetCurrentAnchorDisplaysOnly + 示例强制高亮 |
| F10 | Affix 默认包裹/offsetTop 阈值 | 已覆盖 | TestAnchorAffixDefaultPins + 示例 yAnchor 钉顶 |
| F11 | 无 Scroll 祖先惰性 | 已覆盖 | TestAnchorNoScrollAncestorLazy（affix 两种） |
| F12 | 嵌套 items（垂直） | 已覆盖 | TestAnchorVerticalNestedGeometry + 示例 xAnchor 16 |
| F13 | horizontal 忽略 children | 已覆盖 | TestAnchorHorizontalGeometry（标题数=3） |
| F14 | Bounds 默认 5 | 已覆盖 | TestAnchorDirectionBoundsDefault |
| F15 | 滚动监听从偏移变化触发（布局不重算） | 已覆盖 | settle 只在 off 变化/首帧；示例滚轮/按钮 |
| F16 | 重建/生命周期 | 已覆盖 | 单位矩阵多次重建；容器钩子重建即清（Affix/T1 契约） |
| F17 | 横向溢出可滚（滚轮 X） | 已覆盖 | TestAnchorHorizontalOverflowScroll（真实 WheelEvent） |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| V1 | 行高 22 / link 4·16 / 嵌套 2·16 / 标题 +3 | 已覆盖 | 5.29.3 计算样式实测；TestAnchorVerticalNestedGeometry（18→34、根高 115） |
| V2 | 左轨 2px colorSplit | 已覆盖 | `Color.Split`；像素=Split（明暗） |
| V3 | 垂直 ink 2×22 贴标题顶、x=0 | 已覆盖 | 单测几何 + 视觉像素 Primary + 示例 xAnchor 根 0 |
| V4 | 水平 ink 2px 贴底、left/宽=标题 | 已覆盖 | TestAnchorHorizontalGeometry + 示例 xAnchor 标题 Δ0 |
| V5 | 水平底线 1px Split | 已覆盖 | TestAnchorHorizontalGeometry（line 尺寸） |
| V6 | active 主色/普通 colorText | 已覆盖 | 视觉测试 TextSpec 颜色（明暗） |
| V7 | 无行底/包裹装饰 | 已覆盖 | 视觉测试"行内空白=背景" |
| V8 | showInkInFixed 5.29.3 实测失效 | 已覆盖 | ink 恒显示（单测/视觉/文档）；属性保留 |
| V9 | ink/标题 0.3s CSS 过渡 | N/A | 官方平滑过渡；wg 瞬时切换（静态像素一致；点击滚动动画已对齐），差异卡 |

## 示例域

| ID | 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| E1 | demo 内自滚动（官方 basic 形态） | 已覆盖 | 基本 demo：demo 内 Scroll + 左区块/右锚点；点击/滚轮只动 demo，页面不动；yAnchor Δ0 + Affix 钉顶 |
| E2 | 横向（官方 horizontal） | 已覆盖 | 横向 demo：容器滚动高亮、ink 几何、点击滚到 Part 3；锚点右栏（rightOf 分离） |
| E3 | 静态嵌套（官方 static） | 已覆盖 | 页面级 affix=false；API→本页真实 API 表、Basic/Static demo→真实 demo 卡（doc.AnchorTarget）；缩进 xAnchor 16 |
| E4 | targetOffset（官方 targetOffset） | 已覆盖 | 自定义 demo：yAnchor 24；锚点右栏不重叠 |
| E5 | getCurrentAnchor（官方 customizeHighlight） | 已覆盖 | 强制高亮按钮：显示变、onChange 不变 |
| E6 | onChange 可见 | 已覆盖 | 基本/自定义状态文案（onChange 值） |
| E7 | 真实滚动审计 | 已覆盖 | pages=10 elements=5 failed=0 droppedInput=0；无假滚动注入 |
| E8 | --selfcheck | 已覆盖 | demos=4 apiRows=11 ok |
| E9 | 钉住锚点不与滚动文字重叠 | 已覆盖 | 三 demo 锚点独立右栏；审计 rightOf（anchor Min.X ≥ 区块 Max.X） |

## API 域

| ID | 项 | 状态 | 证据 / 说明 |
|---|---|---|---|
| A1 | items {Href,Title,Children} | 已覆盖 | 示例/单测 |
| A2 | Affix 默认 true | 已覆盖 | `Affix *bool` nil→true；Affix 测试 |
| A3 | OffsetTop/TargetOffset 语义 | 已覆盖 | float32/*float32 |
| A4 | Bounds 5 | 已覆盖 | 零值归一 |
| A5 | GetCurrentAnchor/OnChange/OnClick | 已覆盖 | 单测 + 示例 |
| A6 | SectionTop（根坐标，ok） | 已覆盖 | 所有示例/单测宿主 |
| A7 | Label/ActiveHref（wg 扩展） | 已覆盖 | 示例/单测 |
| A8 | ScrollPos/ActiveKey/Width | 已删除 | 破坏性重写 |
| A9 | getContainer/window 监听 | N/A | 无 OS 滚动内容；Scroll 祖先等价（差异卡） |
| A10 | 外部 href/target/replace/history | N/A | 无浏览器历史 |
| A11 | style/className/rootClassName | N/A | 无 CSS 类体系 |
| A12 | 横向 scrollIntoView 自动横移 | N/A | 差异卡（溢出可滚轮横移） |
| A13 | maxHeight/省略号 | N/A | 差异卡 |
| A14 | 键盘 Tab/Enter 激活 | N/A | 官方浏览器 `<a>` 默认可聚焦；wg 仅指针命中（差异卡） |

## 验证入口

```bash
go test ./wg/widgets -run 'TestAnchor|TestScrollScope' -count=1
go run ./wg/examples/anchor --audit      # pages=10 failed=0（18 用例）
go run ./wg/examples/anchor --selfcheck  # demos=4 apiRows=11
go test -tags gateprobe ./wg/internal/gate/probes -run '^TestProbeAnchor100$' -count=1
```
