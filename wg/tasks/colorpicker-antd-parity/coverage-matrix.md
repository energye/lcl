# ColorPicker 验收矩阵（antd 5.29.3）

> 基准：`components/color-picker` 源码 + UMD 实测（task plan.md §1）。
> 状态：`已覆盖`（测试/审计能证明）、`N/A`（wg 无此概念）。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 点击触发框开/关面板（外点/Esc 关） | 已覆盖 | TestColorPickerContainerOpenPick；spec「点击开面板」「Esc 关闭面板」 | T1 |
| F2 | SV 面板点击/拖拽取色（面板保持） | 已覆盖 | TestColorPickerContainerOpenPick/Drag；spec「点 SV 取色且面板保持」 | T2 |
| F3 | 色相/alpha 滑条点击/拖拽 | 已覆盖 | TestColorPickerDrag；spec「alpha 滑条点击同步步进」 | T2 |
| F4 | 预设点击设色（含 cleared 恢复） | 已覆盖 | TestColorPickerClear；spec「预设勾选与折叠组展开取色」 | T4 |
| F5 | 预设分组展开/收起（defaultOpen） | 已覆盖 | spec 折叠组展开后点击 index 19 取色成功 | T4 |
| F6 | format 切换 HEX/HSB/RGB（输入区+触发文本） | 已覆盖 | TestColorPickerFormatSwitch；spec「format 下拉切换到 RGB」 | T3 |
| F7 | hex 输入提交（6/8 位，非法不提交） | 已覆盖 | TestColorPickerHexInput；spec「hex 输入提交联动」 | T3 |
| F8 | RGB/HSB/alpha 步进提交与钳制 | 已覆盖 | 单测覆盖 alpha/钳制；spec alpha 步进 15 同步 | T3 |
| F9 | allowClear：面板清除→cleared（OnClear） | 已覆盖 | TestColorPickerClear 回调序；spec「面板清除→触发块变红斜线」 | T4 |
| F10 | disabled 不可开面板 | 已覆盖 | spec「禁用点击不弹面板且底色灰」（overlay 0） | T1 |
| F11 | disabledAlpha 隐藏 alpha 且提交 alpha=1 | 已覆盖 | TestColorPickerAlpha（commitValue 分支） | T3 |
| F12 | 值输出 #RRGGBB(AA)、OnChange/OnClear | 已覆盖 | TestColorPickerAlpha/Clear | T1/T4 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 触发盒 24/32/40、radius 4/6/8、padding 3、border #D9D9D9 | 已覆盖 | spec 三档几何；TestColorPickerTriggerPixels 边框色 | T1/T6 |
| V2 | 色块 16/24/32 + conic 棋盘 + inset 描边 | 已覆盖 | spec 色块几何；像素色块 #1677FF | T1/T6 |
| V3 | hover #4096FF、开态主色 + 2px controlOutline 环 | 已覆盖 | TestColorPickerTriggerPixels；spec borderColor 两断言 | T1/T6 |
| V4 | disabled 底/字/光标 | 已覆盖 | TestColorPickerDisabledPixels + spec 底色 #F5F5F5 | T1/T6 |
| V5 | showText 文本几何与格式文本 | 已覆盖 | spec「编码文本 hex/hsb/rgb」「showText 文本」 | T1/T6 |
| V6 | cleared 块（Split 边+红斜线）+“透明” | 已覆盖 | TestColorPickerClearSlashPixels；spec 红斜线块+透明文本 | T4/T6 |
| V7 | 面板 258/12、palette 234×160/handler 16 | 已覆盖 | spec 开面板几何（color-panel 258、color-sv 234×160） | T2/T6 |
| V8 | 滑条 8 高+预览 28×28+12 间距 | 已覆盖 | spec color-hue 高 8 / color-preview 28 | T2/T6 |
| V9 | 输入区 24 高行列（format/hex/alpha） | 已覆盖 | spec 编码/输入用例（结构存在 + 步进文本） | T3/T6 |
| V10 | 预设 24 格/6 间距/勾选/bright 勾色 | 已覆盖 | TestColorPickerPresetKeyBright；spec 勾选 count 1 | T4/T6 |
| V11 | 分割线 1px Split margin 12/8 | 已覆盖 | 节点 color-divider 存在；实现按 antd 值 | T4/T6 |

## 示例域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| E1 | 官方 demo 映射：基础/尺寸/禁用/清除/编码/预设/渲染文本 | 已覆盖 | 7 卡 demo + spec 段名一致 | T5 |
| E2 | 不支持清单：trigger/trigger-event/panel-render/line-gradient/controlled/pure-panel | N/A | alignment-cards/colorpicker.md 台账 | T5 |
| E3 | spec 段名=demo 标题、API 行数一致 | 已覆盖 | structure 校验绿 | T5 |
| E4 | `--audit failed=0` | 已覆盖 | pages=9 failed=0（66 findings，三连绿） | T5 |

## API 域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | Value/Defaults/OnChange/Show/Close/IsOpen 保留 | 已覆盖 | 编译 + 单测/示例在用 | T1 |
| A2 | ShowText/Size/Disabled/AllowClear/DisabledAlpha/Format/OnFormatChange/OnClear | 已覆盖 | API 表 + demo + spec | T1/T3/T4 |
| A3 | Presets []ColorPreset（Label/Colors/DefaultOpen/Key） | 已覆盖 | 示例双组 + 单测组折叠 | T4 |
| A4 | 删 Width/ShowAlpha（破坏性，示例/单测同步） | 已覆盖 | 全仓 grep 无残留 | T1/T6 |