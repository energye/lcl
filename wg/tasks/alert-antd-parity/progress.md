# Alert antd 对齐 · 进度记录

## 2026-12-06 · A0 规格冻结与任务建档

### 基线结果

- 现有 Alert（`wg/widgets/feedback.go`）：四类型语义底 + showIcon 16px +
  Title/Description + 固定 × 回调；无自关闭/动画/banner/action/icon/
  closeText/afterClose。
- 现有 spec（`wg/examples/alert/spec.json`）：2 段 8 用例，固化错误视觉
  （“标题文字为语义色（Primary）”；底色断言本身正确）。
- 最近审计报告（`.shots/audit/alert/report.json`）：failed=0
  （错误视觉被审计固化）。

### 官方基准（antd 5.29.3 实测）

- `Alert.tsx`：type undefined → banner?warning:info；showIcon undefined +
  banner → true；closable/closeText/closeIcon 共同决定可关闭；
  DOM 序 = icon → content(message,description) → action → close；
  关闭按钮 12px、margin-left 8、colorIcon/hover colorIconHover；
  icon 14（有描述 24）、margin-end 8/12；默认 padding 8×12、有描述
  20×24、radius 8、边框 1px colorXxxBorder；关闭动画 0.3s
  max-height+padding+opacity 折叠，afterClose 动画结束回调。
- token 数值（`theme.getDesignToken()` 实测）：light 状态底/边
  #E6F4FF/#91CAFF、#F6FFED/#B7EB8F、#FFFBE6/#FFE58F、#FFF2F0/#FFA39E；
  dark #111A2C/#15325B、#162312/#274916、#2B2111/#594214、
  #2C1618/#5B2526；colorIcon light rgba(0,0,0,.45) / dark
  rgba(255,255,255,.45)，hover 0.88/0.85。

### 决策冻结（与 plan.md D1–D12 一致）

- D1 API：Title→Message；Type 零值 AlertAuto（banner→warning）；
  ShowIcon *bool；新增 Banner/Icon/CloseIcon/CloseText/Action/AfterClose；
  保留 Closable/OnClose/Width（Width 为 wg 布局必需）。
- D2/D3 调色板与视觉全部取官方 token 数值。
- D4 关闭：自持状态 + 320ms 折叠动画 + AfterClose 一次；减少动效瞬完。
- D5 banner：无边框/radius 0、默认 warning + 图标。
- D6 hover：关闭图标 Icon→IconHover。
- D7 图标沿用 wg outline 近似（全局图标纪律）。
- D8 主题：新增 6 token；修正 dark 状态底与 light DangerBg 漂移。
- D9 N/A：role/aria、CSS 类、DOM button 焦点、ReactNode/外部库 demo。
- D10 示例 7 个官方 demo 形态。
- D11 动画复用 Controller/uiTimer/PostUI/SetAnimating，不新增原语。
- D12 §6A 100 实例探针。

### 下一步

- A1：主题 token 扩展与修正（RED：黄金值引用未定义 token）。

## 2026-12-06 · A1 主题 token 扩展与修正

### 实现

- `ColorTokens` 新增 `InfoBorder/SuccessBorder/WarningBorder/DangerBorder`
  与 `Icon/IconHover`（亮暗两套，数值均取 antd 5.29.3 `theme.getDesignToken()`
  实测）。
- 修正漂移：暗色状态底 `InfoBg #111A2C / SuccessBg #162312 /
  WarningBg #2B2111 / DangerBg #2C1618`；亮色 `DangerBg #FFF2F0`。
- `theme_test.go` 黄金值补齐（亮暗各 10 项）。

### RED → GREEN

- RED：黄金值引用未定义字段（编译失败 9 处）。
- GREEN：`go test ./wg/theme -count=1` PASS。

## 2026-12-06 · A2 Alert 组件重写

### 实现

- API：`Title→Message`；`Type` 零值 `AlertAuto`（banner→warning，否则
  info）；`ShowIcon *bool`（nil：banner 默认 true）；新增 `Banner/Icon/
  CloseIcon/CloseText/Action/AfterClose`；保留 `Closable/OnClose/Width`。
- 结构：根 Flex 行 = 图标 → 内容列 → action → close（antd DOM 序）；
  内容列按预测量宽固定排版（图标/action/关闭先量自然宽再算 contentW——
  横向 Flex 自然高度不计 flex 子项，改用引擎既有“预测量”手法）。
- 视觉：语义底/语义边框 1px、radius 8、内距 8×12（带描述 20×24）、
  message 14/16（带描述 +8 底距）、description 14 colorText、图标 14/24
  与 8/12 间距、关闭 12/8、悬停 Icon→IconHover；banner 无边框/圆角。
- 关闭动画：Controller（320ms、EaseInOut）+ uiTimer(16ms) + PostUI；
  高度/上下内距按进度折叠、透明度渐隐、SetClip 裁剪溢出；`OnClose`
  立即一次、`AfterClose` 动画结束一次；减少动效瞬完；关闭后 0 高空盒。
- 命中锚：`alert/alert-icon/alert-message/alert-description/alert-action/
  alert-close/alert-closed`。

### RED → GREEN

- RED：旧布局实测根高 16（flex 内容列不参与横排自然高度）、关闭 50%
  高度 14 而非 18.5——先红暴露引擎约束，再改预测量结构后转绿。
- GREEN：`alert_test.go` 9 条（默认/banner 语义、亮暗 palette、默认与
  带描述几何、换行、关闭流程、减少动效、CloseText/CloseIcon、Action、
  hover 差分）全绿。

## 2026-12-06 · A4 示例与 spec 重写

### 实现

- 示例 7 个官方 demo 形态：基本 / 四种样式 / 含有辅助性文字介绍 /
  图标（含 24px 带描述与自定义 smile 图标）/ 顶部公告（4 变体）/
  操作（Button action + 点击状态）/ 平滑地卸载（afterClose 切换 +
  重新显示）。
- spec 17 用例：底色 colorRatio、边框 borderColor/borderWidth（实测
  Δ0：SuccessBorder #B7EB8F、InfoBorder #91CAFF、WarningBorder #FFE58F、
  DangerBorder #FFA39E）、默认 37 / 带描述 93 / message 16（24 行高）、
  图标 14/24 与语义色占比、banner 无边框、action 右邻内容、点击 action
  状态、平滑卸载 absent + afterClose 文案 + 重新显示。
- app 示例与 `widget_usage_test` 同步 Message/*bool。

### 验收

```bash
go run ./wg/examples/alert --selfcheck  # demos=7 apiRows=9 ok
go run ./wg/examples/alert --audit      # pages=15 failed=0
go build ./wg/...                       # PASS
go test -count=1 ./wg/theme ./wg/widgets # PASS
```

### 备注

- audit 的 `elements=0` 是本窗无交互模板（旧报告 4 为旧断言计数），
  failed=0 与 17 用例明细为准。

## 2026-12-06 · A6 §6A 性能探针

### 探针

- `wg/internal/gate/probes/alert_test.go`（gateprobe）
  `TestProbeAlert100`：1900×1000 满屏 100 个 Alert（图标+描述+可关闭，
  最重布局），覆盖 mount+首帧、稳态帧、单实例失效重绘（整页重建）、
  关闭按钮真实点击链路与 320ms 折叠动画帧。
- 注册：`wg-gate probe new --id alert-perf-100`；
  命令 `go test -tags gateprobe ./wg/internal/gate/probes -run ^TestProbeAlert100$`。

### 实测（本机）

- mount+首帧（100 实例）：**13.3–14.6ms**（阈值 50ms）；
- 稳态帧 P95：**0ms**（≤2ms）；单实例失效重绘：**9.3–12.6ms**（≤16ms）；
- 关闭动画有效帧 P95（连关 3 条、21 帧样本）：**11.1–12.0ms**（≤16ms）；
- 动画结束断言：`alert-close` 100→97（3 条 Alert 完成卸载）。

### 备注

- headless 手动泵下 uiTimer 投递按帧落栅栏，320ms 动画实际约 7 个有效帧；
  连关 3 条后 P95 不再是“取最大值”，对单帧负载尖峰稳健。
- **动画期改为原地改节点**（高度/上下内距/透明度 + RequestFrame），不再
  每帧 MarkDirty 整页重建——首版整页重建在负载下 P95 16.9ms 超预算，
  原地改属性后布局帧只重排重画可见区，P95 稳定在 12ms 内。

## 2026-12-06 · A7 全量门禁与任务收口

- `go run ./wg/cmd/wg-gate run`：**PASS tree=3a171a13，audits=110/110**
  （含 build/vet/checkdeps、全量 go test、diag 全矩阵、四目标交叉编译、
  全部 §6A 探针；alert-perf-100 PASS）。
- `wg-gate task close`：**CLOSED**；重新暂存任务证据后
  `check --tree 09b31493` **PASS**（仅任务证据漂移）。
- 示例审计：`alert --audit` pages=15 failed=0（17 用例）；
  `alert --selfcheck` demos=7/apiRows=9。
- 文档（根仓库）：antd-parity Alert=对齐、coverage-audit 增补、
  `alignment-cards/alert.md`；spec/demo/API 一致。
- 状态：**commit-ready（lcl 19 文件 + 根仓库文档 3 文件），等待真窗复验
  与提交授权。**
