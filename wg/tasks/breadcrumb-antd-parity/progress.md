# Breadcrumb antd 对齐 · 进度记录

## 2026-12-08 · T0 规格冻结与现状基线

### 基线结果

- `go test ./wg/widgets -run TestBreadcrumb -count=1` → PASS（0.17s，2 条）。
- `go run ./wg/examples/breadcrumb --audit` → EXIT=0，
  `pages=1 elements=0 failed=0`；spec 2 段 7 例（三级路径 3 + 下拉菜单 4）。
- 生产代码零改动；本任务仅新增计划/矩阵/进度。

### 现状盘点（与 antd 5.29.3 源码对照）

| 项 | 现状 | 官方 |
|---|---|---|
| 分隔符 | 硬编码 `›`，TextFaint | 默认 `/`，`separator` 可自定义，colorTextDescription |
| 项色 | TextMuted（0.65） | itemColor = colorTextDescription（0.45） |
| 行盒 | 文本自然高 17.78，无内距/外边距 | 22 行盒、link padding 0 4 / margin -4、radius 4 |
| 悬停 | 无（仅指针） | link/overlay-link：前景 colorText + 底 colorBgTextHover |
| down 图标 | 10px 固定 TextFaint | 12px（fontSizeIcon）继承当前文字色 |
| 菜单触发 | click 开/关（第 122 轮取舍） | hover（150ms 进 / 100ms 离） |
| 菜单末项 | 禁止（`!last`） | 允许（separator=''，仍渲染 Dropdown） |
| 菜单面板 | padding 10 / 圆角 6 / 宽 +40 / 行无 hover | 行 padding 5×12、radius 4、宽 +24、hover FillHover；面板 4/8/次级阴影 |
| 换行 | Flex 无换行 | `ol` flex-wrap: wrap |

### 决策冻结（与 plan.md D1–D10 一致）

- D1 基准 5.29.3 源码；项色勘误为 colorTextDescription（0.45）。
- D2 Breadcrumb 级 `Separator string`（空=默认 `/`）；逐项分隔符 N/A。
- D3 盒模型逐值：22 行盒、link 4/-4/radius4、separator margin 8、down 12/间距 4。
- D4 API 保留 Items/OnClick/OnMenuClick/Menus；非末项（OnClick|menu）=链接语义；
  末项当前页不可点（全局回调直译简化）。
- D5 菜单改 hover 触发（150/100ms），Esc/外点关闭；末项菜单允许。
- D6 面板 antd 度量（4 内距/radius 8/行 32·5×12·radius 4/FillHover）。
- D7 `scene.Wrap` 引擎修复：子项主轴自然宽（max-content 语义），补回归。
- D8 主题新增 `TextDescription` 与 `BgTextHover` 语义 token（明暗双值）。
- D9 色过渡/滑入动画不做（瞬时，终态一致）。
- D10 withIcon/withParams/separator-component/RTL 等 N/A 如实标注。

### 引擎缺口（T3 依据）

- `desiredWrap`/`placeWrap` 以父宽有界约束测文本子节点：`desiredText`
  对“有界宽 + 无显式 MaxWidth”返回整行宽 → 文本项被拉伸成一行一个。
  实测：Wrap 内三个文本子节点 bounds 均为 400 宽、三行。CSS flex-wrap 下
  子项主轴取 max-content，应为本帧自然宽。T3 修复为无界测量。

### 下一步

- T1：主题语义 token（TextDescription/BgTextHover）+ 测试。

## 2026-12-08 · T1 主题语义 token

### 实现

- `ColorTokens` 增 `TextDescription`（light #8C8C8C / dark #7E7E7E，均为
  colorTextDescription .45 实色等价）与 `BgTextHover`（light
  rgba(0,0,0,.06)=a15 / dark rgba(255,255,255,.12)=a31，即
  colorBgTextHover=colorFillSecondary；与 FillHover 的 colorFillTertiary
  区分——Breadcrumb 链接悬停底比菜单项悬停底重一档）。
- `theme_test.go` 明暗双主题逐值断言。

### 验收

```bash
go test ./wg/theme -count=1   # PASS
```

## 2026-12-08 · T3 Wrap 引擎修复（先于 T2 落 Breadcrumb 的依赖）

### RED → GREEN

- RED：`TestWrapTextNaturalWidth` 失败——Wrap 内三个文本子节点 bounds 均为
  400 宽（desiredText 对有界宽回填整行宽），一子一行。
- 修复 `placeWrap`/`desiredWrap`：子项测量改 `Unbounded()`（CSS flex-wrap
  的 max-content 语义）；`desiredWrap` 主轴上限优先取节点显式
  SetWidth/SetHeight（CSS width 固定按自身宽换行）。
- GREEN：文本自然宽和（28/6/56）、同行 y 一致、x 紧密相接；宽 40 时
  两行、超宽项溢出保持自然宽。

### 验收

```bash
go test ./wg/scene -count=1   # PASS
```

## 2026-12-08 · T2 Breadcrumb 重写

### 实现（display.go）

- 根 `scene.Wrap(Horizontal,0,0)`（antd ol flex-wrap）；分隔符 Text 节点
  （默认 "/"、Separator 自定义、colorTextDescription、margin-inline 8、
  `breadcrumb-separator` 锚）。
- `crumbItem`（controlBase 跨重建持稳）三形态：
  - overlay-link（menu）：22 高、padding 0 4、margin-inline -4、radius 4、
    down 图标 12 继承字色、间距 4；hover 底 BgTextHover + 前景 colorText；
  - 链接（OnClick 非末项）：同盒模型，hover 同视觉；点击 OnClick；
  - 纯文本（span）：22 行盒、无内距/悬停、`breadcrumb-item` 被动锚。
- 菜单 hover 触发：Enter 150ms 开（mouseEnterDelay）/ Leave 100ms 关
  （mouseLeaveDelay）；面板 Enter 保持、Leave 延时关；行 down 关面板 +
  OnMenuClick；Esc/外点关闭；末项允许菜单（当前页 0.88 + 底 hover）。
- 面板度量：内距 4、radius 8、次级阴影；行 32 高（22+5×2）、横内距 12、
  radius 4、hover FillHover。
- 修复：openIdx/showIdx 零值（0）被误判为"项 0 已开"——首 Build 初始化
  -1（审计 hover 开层 0 的根因）。

## 2026-12-08 · T4 单测 + 像素

- `display_test.go`：BreadcrumbClick（保留）/Separator（默认+自定义+色+
  8 间距）/BoxModel（22 高/padding/margin/radius/半行距/hover 状态转移与
  还原）/Menu（menuOf 越界/末项菜单/12 图标/回调签名）/Wrap（400 宽一行、
  y 换行）。
- `breadcrumb_visual_test.go`（像素）：hover 盒底 #F0F0F0（0.06 合成，
  非 FillHover #F5F5F5）、圆角外近白透底、直边中段悬停底、前景转
  colorText、移出还原；暗色按 rgba(255,255,255,.12) 与页面底合成断言；
  菜单 overlay-link 悬停底/前景/12 图标。

```bash
go test ./wg/widgets -run 'TestBreadcrumb' -count=1   # 8 条全 PASS
```

## 2026-12-08 · T5/T6 示例与审计

- 示例 4 卡：基本路径 / 自定义分隔符（>）/ 下拉菜单（hover 开层、子项
  down 回显、末项菜单）/ 换行（240 宽容器）；API 5 行；各卡锚文本互不
  共享（避免 text 锚撞车）。
- spec.json 4 段 15 例：末项深色、可点项 0.45、盒高 22、盒边距 4
  （=8 分隔 margin − 4 内距）、hover 前景 colorText、点击回显、分隔符 >、
  hover 开层/移出关/Esc 关/子项 down 回显/末项菜单、换行 yAnchor Δ0。
- `go run ./wg/examples/breadcrumb --audit` → EXIT=0，
  pages=3 failed=0（24 项断言全过）。

## 2026-12-08 · T7 文档与台账

- `antd-parity.md` Breadcrumb 行重写（全量对齐 + 差异如实）；
  `coverage-audit.md` 导航段 Breadcrumb 注记扩展；
  `alignment-cards/breadcrumb-overlay.md` → `breadcrumb.md` 全量重写
  （语义/API 直译/数值/实现要点/已知差异/验证）；
  `wg/examples/README.md` 描述更新。

## 2026-12-08 · T8 §6A 性能

- `wg/internal/gate/probes/breadcrumb_test.go`（gateprobe）：
  100 实例（混合链接/菜单/纯文本）mount=12.7ms、稳态 P95=0ms、
  单实例悬停重建 4.2ms、菜单 hover 重建 10.9ms、浮层打开
  ≈150.8ms（antd mouseEnterDelay 语义）+ 面板构建帧 3.4ms、
  面板行 3 项；无悬停风暴（builds=3）。
- 注册 `gate.probes.json`（breadcrumb-perf-100）+ 任务 probe.json。

## 2026-12-08 · T9 全量门禁（进行中）

- `go build/vet ./wg/...`、checkdeps、`go test ./wg/...`、
  diag 全矩阵、110 窗真窗审计、四目标交叉编译由 `wg-gate run` 统一执行。

### T9 结果（2026-12-08）

- `wg-gate task verify`：PASS（tree 6d7dc9d5；探针 breadcrumb-perf-100
  13.2s exit 0）。
- `wg-gate run`（tree 22c2a60c）：**PASS**——195 步全 PASS，
  **audits=110/110**（failed=0 / timedOut=0），build/vet/checkdeps/
  test（含 examples/gates 全窗 selfcheck）/四目标交叉编译/diag 全矩阵/
  52 个性能探针全部通过。
- `wg-gate task close`：**CLOSED**（gateReport
  `.shots/gates/report-22c2a60c…json`）。
- 剩余：用户真窗复验（官方 basic/separator/overlay 逐项）+ 提交授权。

## 2026-12-08 · 反馈轮（真窗复验打回 3 项）

### 问题与修复

1. **末项/分隔符高度偏上（2px）**：纯文本项用 22 行高 Layout，但引擎
   行盒把字形从行盒**顶部**排起（不加 CSS 半行距），字形比 antd 高约
   0.2em（实测 ink 顶 11 vs 13）。修法：内容统一「自然布局 + 半行距
   margin-top」并包进固定 22 盒（含纯图标项内容高 14、半行距 4）；
   分隔符同样盒装。复验：三项文字 ink 顶均为 y=13，同基线。
2. **下拉菜单只能悬停弹出**：新增点击开合（`toggleMenu`）——关闭态 tap
   即刻开层（停悬停待开计时器；计时器闭包加 openIdx 守卫防重开）；
   弹层开着时 down 被弹层外点吞掉，tap 不触发，天然只关闭。
3. **官方 withIcon 示例未支持**：新增 `Icons []string` 并行数组
   （antd items[].icon 直译）——14px（iconFontSize）继承字色、距文本 4、
   标题空=纯图标项；示例新增「带图标」卡（纯图标链接/图标+文本/纯文本
   当前页，官方 withIcon 直译）。

### 验证

- 单测 6 条（新增 TestBreadcrumbIcons）+ 像素 3 条全 PASS。
- spec 5 段 20 例 29 断言：新增「点击带菜单项同样弹出」「前置图标
  14×14」「图标+文本链接 .45」「末项深色（图标卡）」「点击纯图标链接
  回显」；`--audit` pages=5 failed=0。
- 文档：parity 行/卡片/README 同步（图标、点击开合、半行距修正）。
- 待：全量门禁重跑（verify → run → close）。

### 反馈轮门禁结果（2026-12-08 晚）

- verify：PASS（tree 8032ac；探针通过）。
- `wg-gate run` 第 2 次（tree 20d88fa）：alert/autocomplete 两项**其它
  组件**探针时间尖峰失败（隔离复跑余量充足，见 issues.md），非代码
  回归；第 3 次（tree ef024e4）：mentions 审计窗口启动挂起（≥3m；
  隔离复跑 EXIT=0），亦为环境瞬时；第 4 次在同一 tree ef024e4 重跑：
  **PASS——195 步全 PASS、audits=110/110、0 FAIL/TIMEOUT**。
- `wg-gate task close`：**CLOSED**（gateReport
  `.shots/gates/report-ef024e4b…json`）。
- 剩余：用户真窗复验（反馈 3 项 + 官方 demo 对照）+ 提交授权。
