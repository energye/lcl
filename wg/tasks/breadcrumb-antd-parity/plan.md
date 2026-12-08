# Breadcrumb antd 对齐（分隔符/链接悬停/下拉菜单/换行）· 组件开发计划

> 状态：NEW（T0 基线审计完成：现状 2 段 7 例全绿，但与官方 5.29.3 语义存在系统性差异）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/display.go`（Breadcrumb）
>
> 关联：`wg/theme/theme.go`（TextDescription/BgTextHover 语义 token）、
> `wg/scene/layout.go`（Wrap 自然宽测量）、`wg/widgets/dropdown.go`（浮层
> 面板先例）、`wg/widgets/icon.go`（down 图标）、`wg/examples/breadcrumb/`、
> `docs/wg-engine/antd-parity.md`、`docs/wg-engine/coverage-audit.md`、
> `docs/wg-engine/alignment-cards/breadcrumb-overlay.md`
>
> 基准：**antd 5.29.3** `components/breadcrumb/{Breadcrumb.tsx,
> BreadcrumbItem.tsx,BreadcrumbSeparator.tsx,useItemRender.tsx,style/index.ts}`、
> `components/dropdown/style/index.ts`、`components/menu/style/index.ts`、
> `components/theme/util/alias.ts` 与官方 demo（basic / separator / overlay；
> withIcon、withParams、debug-routes、separator-component 为 ICON/路由/组件组合
> 语义，见差异清单）。

---

## 0. 新会话先读

1. 本文件；
2. `wg/widgets/display.go` 的 Breadcrumb（现状：`›` 硬编码分隔符、0.65 次级色、
   无悬停、click 触发菜单、Flex 无换行）；
3. `wg/widgets/control.go`（controlBase/tapHandler/attach：悬停重建与
   RetargetAnchors 改锚）；
4. `wg/widgets/dropdown.go`（浮层面板白底/圆角/阴影/行 hover/延迟隐藏先例）；
5. `wg/scene/layout.go`（placeWrap/desiredWrap：当前文本子节点被父宽拉伸的
   引擎缺口）；
6. `wg/examples/breadcrumb/{main.go,spec.json}`；
7. `docs/wg-engine/antd-parity.md` Breadcrumb 行、
   `alignment-cards/breadcrumb-overlay.md`（第 122 轮 overlay 卡，本轮扩展重写）。

### 已确认的规格边界（决策，先冻结再实现）

- **D1 基准**：antd 5.29.3 源码真值。样式源：breadcrumb `style/index.ts`
  （token 默认 itemColor/linkColor/separatorColor = colorTextDescription，
  lastItemColor/linkHoverColor = colorText，link 盒 22 高/4 内距/-4 外边距/
  4 圆角，separator 外边距 8，overlay-link 同款盒 + down 图标 12）。
  **勘误**：现状 item 用 0.65 次级色（TextMuted）无源码依据；官方为
  colorTextDescription 0.45（light #8C8C8C / dark #7E7E7E）。
- **D2 分隔符**：Breadcrumb 级 `Separator string`（antd `separator`，默认
  `/`；空=默认）。逐项分隔符（ItemType `type:'separator'` 与
  `Breadcrumb.Separator` 子组件）为 children 组合 API，wg 无 children，
  N/A 如实标注。分隔符颜色 colorTextDescription、margin-inline 8。
- **D3 盒模型**（逐值照抄官方计算样式）：
  - 根：font 14、行盒 22（lineHeight 1.5714）、flex-wrap；
  - 链接（`<a class="ant-breadcrumb-link">`）：padding 0 4、margin-inline -4、
    height 22、radius 4、inline-block；hover 前景 colorText、底
    colorBgTextHover（light rgba(0,0,0,.06) / dark rgba(255,255,255,.12)）；
  - 纯文本项（无 href/onClick/menu）：span 无 padding/margin，仅继承色；
  - overlay-link（menu 包裹）：同链接盒 + 文本与 down 图标间距 4 + 图标
    12（fontSizeIcon）；hover 前景 colorText + 同底；末项（当前页）
    li 色 colorText，menu 仍渲染（官方允许末项菜单）。
- **D4 API 映射**：`Items []string` 保留。非末项且（OnClick 或 menu）=
  链接语义（悬停视觉 + 指针）；末项为当前页，不可点（wg 全局 OnClick
  的直译简化，官方逐项 onClick 可给末项——如实标注差异）；带 menu 项
  down 不触发 OnClick（菜单拥有交互）。`Hrefs`/`itemRender`/`params`/
  `path`/`routes`/`icons` 为路由/富节点语义，不新增（N/A 标注）。
- **D5 菜单触发**：antd Dropdown 默认 **hover**（rc-trigger
  mouseEnterDelay 0.15s / mouseLeaveDelay 0.1s）。wg 改为悬停触发：
  Enter 150ms 后开层、Leave 100ms 后关层（进入面板取消、离开面板延时关）；
  面板 hover 行高亮（FillHover 底 + radius SM）；行 down 关层 +
  OnMenuClick；Esc/外点关闭（DismissOutsideClick|DismissEsc）。点击触发
  （第 122 轮方案）废除——antd 默认语义优先。
- **D6 菜单位置/度量**：PlacementBottomStart 锚 overlay-link；面板
  padding 4、radius LG 8、Elevation[1] 阴影、Surface 底；行 padding
  5px 12px、高 32（22 行盒 + 上下 5）、radius 4、font 14、colorText；
  hover 底 FillHover（controlItemBgHover = colorFillTertiary）；
  宽 = max 文本宽 + 24（无图标）。
- **D7 换行**：官方 `ol{display:flex;flex-wrap:wrap}`。wg 用 `scene.Wrap`，
  但现引擎 Wrap 以父宽有界约束测文本子节点 → 文本被拉伸成整行（一子一行）。
  按 CSS flex-wrap 语义（子项主轴取 max-content）修复 `placeWrap`/
  `desiredWrap` 为无界测量，并补引擎回归（文本自然宽、多行呼吸、命中不重叠）。
- **D8 颜色 token**：新增 `Color.TextDescription`（light #8C8C8C /
  dark #7E7E7E，both 0.45）与 `Color.BgTextHover`（light a15 /
  dark a31，colorFillSecondary）。现状 theme 的 TextMuted/TextFaint 在
  dark 下语义漂移，不能用单一 token 表达 colorTextDescription。
- **D9 动画差异**：链接色 transition 0.2s 未做（瞬时切换，终态像素一致，
  与 Anchor ink 同纪律）；菜单开合无 slide 动画（瞬时，终态一致）。
- **D10 不做（如实标注）**：withIcon（无 per-item 图标 API）、
  withParams/debug-routes/itemRender（无路由）、separator-component
  （无 children 组合）、RTL、ConfigProvider。

### 差异 → 任务映射

| # | 差异 | 任务 |
|---|---|---|
| 1 | 分隔符 `›` 硬编码、无自定义 | T2 |
| 2 | 项/分隔符色 0.65，官方 0.45 | T1/T2 |
| 3 | 无链接/overlay 悬停视觉 | T1/T2 |
| 4 | down 图标 10px/固定灰，官方 12 继承 | T2 |
| 5 | 菜单 click 触发、面板度量偏（padding 10/圆角 6/宽 +40） | T2 |
| 6 | 末项菜单被禁止，官方允许 | T2 |
| 7 | Flex 无换行，官方 flex-wrap | T3（引擎） |
| 8 | 行盒 17.78 无 22 行盒/无 4 内距 -4 外边距 | T2 |
| 9 | 示例 2 卡、spec 7 例，缺分隔符/悬停/换行覆盖 | T5/T6 |
| 10 | 台账/卡片/README 未收口 | T7 |

### 工程约束

- 先 RED 后实现；每轮结束跑聚焦回归，T8/T9 跑全量门禁。
- 不加新定时器原语（uiTimer/PostUI）；不引入第三方依赖；不改无关组件。
- 验收以数值/几何/像素 token 为准，不以截图判定。
- 每轮结果追加 `progress.md`；功能/外观/示例/API 四域矩阵见
  `coverage-matrix.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与现状基线 | 无 | progress/coverage-matrix；parity 行盘点 |
| T1 | P0 | 主题语义 token（TextDescription/BgTextHover） | T0 | `wg/theme/theme.go` + 测试 |
| T2 | P0 | Breadcrumb 重写（盒模型/悬停/菜单 hover/末项菜单） | T1 | `wg/widgets/display.go` |
| T3 | P0 | Wrap 引擎语义修复（自然宽测量） | T0 | `wg/scene/layout.go` + 回归 |
| T4 | P0 | 单测 + 像素视觉用例 | T2/T3 | `display_test.go`、`breadcrumb_visual_test.go` |
| T5 | P0 | 示例重写（基本/分隔符/下拉菜单/换行） | T2 | `wg/examples/breadcrumb/` |
| T6 | P0 | 审计 spec 重写与真窗审计 | T5 | spec.json + `--audit` 全绿 |
| T7 | P1 | 文档与台账同步 | T6 | parity/coverage/对齐卡/README |
| T8 | P1 | §6A 性能与压力 | T4 | `gateprobes` 探针 + 100 实例 |
| T9 | P0 | 全量门禁与任务收口 | 全部 | diag 矩阵、110 审计、四目标、verify/close |

## 2. 任务详情

### T0 · 规格冻结与现状基线

- 基线：`go test ./wg/widgets -run TestBreadcrumb -count=1` PASS；
  `go run ./wg/examples/breadcrumb --audit` EXIT=0（2 段 7 例）。
- 冻结 D1–D10；建覆盖率矩阵（功能/外观/示例/API 四域）。
- 生产代码零改动。

### T1 · 主题语义 token

- `ColorTokens` 增 `TextDescription`（light RGBA(140,140,140)、dark
  RGBA(126,126,126)）与 `BgTextHover`（light RGBAa(0,0,0,15)、
  dark RGBAa(255,255,255,31)）。
- 测试：theme_test 增两行 want；暗色合成校验（#303030 等价）。
- 验收：`go test ./wg/theme -count=1`。

### T2 · Breadcrumb 重写

- 结构：根 `Wrap(Horizontal, 0, 0)`；每项 `crumbItem`（controlBase，
  跨重建持稳）→ 22 行盒（文本自然高 + 半行距上移）/链接盒（padding 0 4、
  margin -4、radius 4、hover FillBgTextHover）/overlay-link（+down 12、
  间距 4）；分隔符 Text 节点（margin-inline 8、TextDescription、
  label `breadcrumb-separator`）。
- 悬停：tapHandler 置 hover → 重建（稳定 ctlKey 防悬停风暴）；
  链接与菜单项 hover 前景 Text。
- 菜单：hover 150ms 开 / 100ms 延迟关；面板行 Enter/Leave；行 down →
  OnMenuClick + 关；Esc/外点关闭；末项允许菜单（无分隔符）。
- RED 先行：结构断言（22 行长、4 内距、8 间隔、12 图标）→ 实现。

### T3 · Wrap 引擎修复

- `desiredWrap`/`placeWrap` 子节点测量改 `Unbounded()`（CSS flex-wrap
  max-content 语义）；补 `TestWrapTextNaturalWidth`（两文本项一行、
  宽=自然宽和、第二行回卷、命中不重叠）与现有 Spacer 用例回归。
- 验收：`go test ./wg/scene -count=1`。

### T4 · 单测 + 像素

- `display_test.go`：点击索引（含分隔符节点序列）、Separator 默认/自定义、
  菜单 last 项、hover 状态转移、22 行盒几何、wrap 双行。
- `breadcrumb_visual_test.go`：默认分隔符/项色 0.45、末项 0.88、hover
  底 #F0F0F0 + 前景 #1F1F1F、圆角 4 角透底、down 图标 12 几何。
- 验收：`go test ./wg/widgets -run TestBreadcrumb -count=1`。

### T5 · 示例重写

- demo 1 基本路径：4 项 `/` 分隔 + 点击回显；
- demo 2 自定义分隔符：`Separator: ">"`（官方 separator demo）；
- demo 3 下拉菜单：hover 开层（含末项菜单）、子项 down 回显、
  移出关闭；
- demo 4 换行：240 宽容器内 5 项自动换行（官方 flex-wrap 语义）。
- API 表 5 行；What 文案同步（hover 触发、自定义分隔符）。

### T6 · 审计 spec

- 段 1 基本路径：末项 colorRatio Text、可点项 colorRatio
  TextDescription、点击回显、hover 前景 colorRatio Text + colorDelta 底、
  项高 22、分隔符间距 8；
- 段 2 自定义分隔符：`breadcrumb-separator` text `>`；
- 段 3 下拉菜单：hover 开（overlay 1 + 子项 exists）、moveOut 关、
  子项 down 回显、Esc 关、末项菜单 hover 开；
- 段 4 换行：248 宽下第二行 y 锚定（yAnchor 第一项 + 22）。
- `go run ./wg/examples/breadcrumb --audit` 必须 0 失败。

### T7 · 文档与台账

- parity Breadcrumb 行重写（对齐 + 差异如实）；
- coverage-audit 增补（Breadcrumb 从 overlay 增补到完整语义）；
- 对齐卡 `breadcrumb-overlay.md` 重写为组件全量对齐卡（重命名为
  `breadcrumb.md`，更新引用）；
- README 示例描述更新。

### T8 · §6A 性能

- `wg/internal/gate/probes/breadcrumb_test.go`（gateprobe）：
  100 实例（25×4 组，含菜单项）mount+首帧、稳态 P95、单实例失效重绘、
  浮层开 ≤16ms；注册 `gate.probes.json` + 任务 probe。
- 验收：探针 PASS 并记录数值。

### T9 · 全量门禁与收口

- `go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps &&
  go test -count=1 ./wg/...`；
- `wg-diag` 全命令矩阵（05 §6）；
- 全功能窗真窗审计（110 窗，枚举一致）；
- 四目标交叉编译 + `git diff --check`；
- `wg-gate task verify → run → close`；等用户真窗复验与提交授权。

## 3. 明确不做 / 已知差异（写进文档）

1. `Hrefs`/`itemRender`/`params`/`path`/`routes`：无路由（N/A）。
2. withIcon：无 per-item 图标 API（N/A，Icon 可组合进 Items 文本场景除外）。
3. separator-component：无 children 组合 API（N/A）。
4. 色过渡 0.2s 与菜单 slide 动画：瞬时切换，终态一致。
5. 末项 OnClick：wg 全局回调下末项视为当前页不可点（官方逐项可给）。
6. 菜单触发区指针：整块 overlay-link 指针（官方仅锚文本指针）。
7. RTL / ConfigProvider / prefixCls：无 CSS 类体系。

## 4. 每轮命令与门禁

```bash
go test ./wg/scene -run TestWrap -count=1
go test ./wg/theme -count=1
go test ./wg/widgets -run 'TestBreadcrumb' -count=1
go run ./wg/examples/breadcrumb --audit
```

收口（T9）：

```bash
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 5. 交接

- 每轮开始读本文件 + `progress.md` 最新一节；
- 新差异按 `OPEN-*` 记录并归入对应 T，不临时扩大当前轮；
- 用户真窗复验在 T6 后一次，按官方 demo 逐项操作（basic/separator/overlay）。
