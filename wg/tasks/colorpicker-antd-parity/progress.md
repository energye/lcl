# ColorPicker antd 对齐 · 进度记录

## 2026-12-12 · 基准审计（官方 UMD 实测）

- 官方源码缓存 `.cache/antd-colorpicker`（components/style/demo + UMD 测量页），
  触发/面板关键值见 plan.md §1。
- 现状实现审计：触发=42 输入框+恒显 hex、无 size/showText/hover/开态/disabled/allowClear；
  面板 236 宽、SV 220×160、色相/alpha 条 14 高、无预览/无输入区、预设扁平 20；
  ShowAlpha 开关语义（antd 无）。差异清单 → plan.md §3。
- 冻结决策 D1–D9（API 变更、组合复用、缺口边界）。
- 生产代码零改动（本段仅建任务与基准）。

## 2026-12-12 · 实施收口（T1–T7）

### 实现（wg/widgets/colorpicker.go 重写）

- 触发器：32/24/40 盒（sm/md/lg）、24 色块 conic 棋盘（tile 50% 四分格
  TR/BL 填充）+ 内 1px colorFillSecondary、hover #4096FF（SetBox 原地）、
  开态主色 + 2px controlOutline 环、disabled rgba(0,0,0,.04)/.25 文字/
  not-allowed；showText（8/5 尾距、14/16 号字）hex/rgb/hsb 文本与
  `#RRGGBB,NN%`；cleared 触发块（Split 边 + 红斜线圆角裁剪）。
- 面板：258（12 padding + 234）radius 8 + Elevation[1]；SV 234×160
  radius 4、handler 16 白环（inset .25 近似为外 hairline）；滑条容器
  gap 12 + 预览 28×28；hue/alpha 条 8 高棋盘 + 渐变 rail、handle 8 点 +
  12 白环；Down/Drag 连续取色（指针捕获），提交后面板保持。
- 输入区：format 下拉（第二浮层 68 宽、HEX/HSB/RGB、选中 InfoBg+600）、
  hex input（prefix #、大写、6/8 位提交）、RGB/HSB 三组 + alpha 步进
  （InputNumber Compact，44 宽 alpha；无 % 后缀为已知差异）。
- 预设：Collapse 风格分组（表头 20、箭头 12 旋转、label 12/20、内容
  padding 8 0、24 网格 gap 6）+ 勾选（RGB+A 全等）+ bright 深勾 +
  hover 外环 28/6/FillActive；defaultOpen 默认 true。
- allowClear：操作栏 24 高清除钮（Split 边 + 红斜线，hover 边框
  #D9D9D9）、cleared 语义（Value=""、OnChange("")→OnClear、继续取色
  恢复）。
- 复用：Input（small outlined + Prefix）、InputNumber 新增 `Compact`/
  `HitLabel`（12 号字、左距 4、步进器 16、radius 4；标签可定制）。

### API（破坏性，示例/单测同步）

- 删 `Width`（antd 无；触发宽由内容）、删 `ShowAlpha`（antd alpha 常驻）。
- 新增 `ShowText/Size(ColorPickerSize)/Disabled/AllowClear/DisabledAlpha/
  Format/OnFormatChange/OnClear`；`Presets []string → []ColorPreset`
  （Label/Colors/DefaultOpen/Key）。

### 验证数字

- `go test ./wg/widgets` 全包绿；`TestColorPicker*` 单测 8 条 + 像素 3 条
  连跑稳定。
- 真窗审计 `colorpicker --audit` 三连绿：pages=9 failed=0（66 findings，
  15 用例）。
- §6A 探针 `colorpicker-perf-100`：mount 1.2ms / 首帧 12.1ms /
  开面板 11.0ms（阈值 30）/ SV 取色提交帧 9.9ms（阈值 20）/ 预设组折叠
  5.0ms（阈值 20），best-of-3。

### 差异处置

- 覆盖官方 demo：基础/尺寸/禁用/清除/编码/预设/渲染文本 7 卡；
  trigger/trigger-event/panel-render/line-gradient/controlled/pure-panel
  台账标注不支持（自定义 children、hover 触发、渐变模式等）。
- 已知差异：无浮层箭头、无 CSS 过渡/预设展开动画、InputNumber 步进器
  常显且无 % 后缀、inset 0 0 1px 阴影以外 hairline 近似、presets 勾用
  Icon check（antd 旋转 L 形 2px，视觉等价）。

## 2026-12-12 · 全量门禁收口

- 暂存树 `e70de553` → `wg-gate run` **PASS**：audits=110/110，无
  FAIL/TIMEOUT（报告 `.shots/gates/report-e70de553….json`）。
- `task verify`（tree `12256b4f`，探针 PASS）→ 门禁 → `task close`
  → CLOSED；最终暂存树 `7c5ac7da`（仅 wg/tasks 证据漂移，
  `wg-gate check --tree 7c5ac7da` PASS）。
- 可提交状态（未提交）：lcl 本轮 15 文件；docs 仓
  antd-parity.md / coverage-audit.md / alignment-cards/colorpicker.md。
