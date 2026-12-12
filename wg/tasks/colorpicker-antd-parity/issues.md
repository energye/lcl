# ColorPicker 已知问题登记

> 收口时无 OPEN 项。实施中发现并关闭的问题：

## 已关闭

- ~~OPEN-COLORPICKER-CARET-COMMIT~~：点击 hex 输入框（仅光标/选区变化）
  会触发 Input.OnChanged → 颜色提交 → 面板重建（antd 不提交）。
  - 修复：hex 输入回调对”解析色 === 当前色”短路；单测
    `TestColorPickerHexInput` 覆盖“点入→Ctrl+A/Delete→键入”全链路。
- ~~OPEN-COLORPICKER-DISABLED-SAMPLE~~：审计“禁用底色 #F5F5F5”采样矩形
  与文本右侧重叠（实测 #EFEFEF）。
  - 修复：采样带移到文本下方背景区 `[0.4,0.8,0.5,0.1]`，tol 8。
- ~~OPEN-COLORPICKER-SPEC-STATE-LEAK~~：模板内多个用例共用 fmt-hex
  实例，前序用例 `format→rgb` 后“hex 输入”用例找不到输入框。
  - 修复：format 切换用例改用 fmt-hsb 实例，hex 用例保持初始格式。
