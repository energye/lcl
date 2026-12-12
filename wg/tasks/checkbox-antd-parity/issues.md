# Checkbox 已知问题登记

> 审计阶段未发现功能性缺陷；以下为范围外/不实现项（与 plan.md D1/D8 一致），
> 不阻塞验收，不进入修复轮。

- NOT-DONE-FOCUS-RING：:focus-visible 焦点环（outline 3px #91CAFF offset 1）。
  引擎无键盘/指针输入模态区分，鼠标点击后也会亮环，偏离官方；与 Button 同口径
  不做，台账标注。
- NOT-DONE-TRANSITION：盒色 0.3s 过渡与勾形 scale 弹入（0.2s easeOutBack 延迟
  0.1s）。状态切换为瞬时重建；静态终态像素与官方一致，台账标注。
- NOT-DONE-OPTION-OBJECT：Checkbox.Group 的 Option 对象（per-option disabled /
  title / className / style）与 children 形态。现有 Options []string 范围外。
- NOT-DONE-CONTROLLED-PROPS：checked/defaultChecked 受控/非受控双通道、
  autoFocus/onFocus/onBlur/name。现有 Checked 字段即状态，范围外。