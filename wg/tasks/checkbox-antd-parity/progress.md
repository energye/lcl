# Checkbox antd 对齐 · 进度记录

## 2026-12-12 · T0 官方基准实测与规格冻结

### 官方 UMD 实测（antd@5.29.3 + React18 + dayjs + reset.css，light）

- 盒 16×16 / 边 1px #D9D9D9 / 圆角 4 / 底白；wrapper 行高 22、盒顶 +3（居中）。
- 勾选：主色 #1677FF；勾形 after 5.703×9.141、2px 白右边+底边，矩阵
  `matrix(0.707107,0.707107,-0.707107,0.707107,1.21534,-5.24806)`、origin
  (2.85156,4.57031) → 折线 A(12.608,5.400) B(6.852,11.156) C(3.526,7.830)。
- 半选：白底 + 边 #D9D9D9 + 8×8 主色方块居中 (4,4)-(12,12)。
- hover：未选边 #1677FF；已选底 #4096FF（边透明）；半选边 #1677FF 底白。
- 禁用：底 rgba(0,0,0,.04)、边 #D9D9D9、勾/方块 rgba(0,0,0,.25)、label 同色。
- label span 左右 padding 8；无 label wrapper 宽 16。
- 组：inline-flex + wrap + column-gap 8。
- Wave：勾上方向有（wave-quick），取消勾选无（官方 WaveEffect 跳过未选中）；
  MutationObserver 实测两次点击仅 1 条 ant-wave 节点。
- 焦点环：outline #91CAFF 3px offset 1（不实现，D8）。

### 现状差异

- 勾形偏大/圆头；半选 8×2 横杠 + 恒主色边；已选无 hover；半选点击自动清除；
  组 gap 12 不换行、无尾内距、值序按勾选先后、受控不同步。共 10 项（plan §1）。

### 待办

- T1 视觉重写 → T2 语义 → T3/T4 组 → T5 示例 → T6 spec → T7 探针 → T8 回归 →
  T9 台账/门禁。
## 2026-12-12 · T1–T8 实现与聚焦验证

### T1 视觉（control.go）

- 勾形换官方矩阵折线 A(12.608,5.400)→B(6.852,11.156)→C(3.526,7.830)，
  2px、CapButt+JoinMiter（渲染默认）。
- 半选：8×8 居中方块 (4,4)；边默认 Border、hover Primary；禁用方块 BorderStrong。
- 已选 hover 底/边 PrimaryHover；未选 hover 边 Primary（保留）。
- Wave 颜色由 borderColor → Color.Text（官方 `.ant-checkbox` span currentColor，
  UMD `--wave-color=rgba(0,0,0,.88)`）。

### T2 语义

- 点击半选不再自动清 Indeterminate（只 toggle Checked，官方“只负责样式”）。

### T3/T4 布局与组（group.go）

- 组：`Wrap(H, 8, 0)`；Build 从 Values 同步 Checked；toggle 过滤非 options
  值并按 options 顺序排序。
- 独立形态（Label 非空且默认 HitLabel）行尾内距 8；嵌入形态不加。

### T5 示例（examples/checkbox/main.go）

- 6 卡：基本用法 / 不可用 / 受控的 Checkbox / Checkbox 组 / 全选 /
  布局（选项换行）。check-all 由宿主聚合 parent.Indeterminate/Checked；
  受控卡由宿主状态驱动 checked/disabled + 按钮。

### T6 spec（20 用例）

- `--audit`：pages=6 failed=0（EXIT=0）。首轮 3 个失败均为“点击后仍悬停”
  断言按 Primary 写：官方语义下已选+hover = PrimaryHover（修正预期即绿）；
  已选盒的 borderColor 扫描会撞白色勾形端帽（测量口径），移除该冗余断言。

### T7 §6A

- `checkbox-perf-100`：mount 8.55ms、稳态 P95 0ms、失效重绘 best 5.99ms、
  勾选帧 4.99ms（阈值 250/16/30/30ms）。

### T8 嵌入回归

- `go test ./wg/widgets ./wg/theme ./wg/scene` 全绿。
- tree/transfer/cascader/form 真窗 `--audit`：failed=0（transfer elements=27）。

### 待办

- 用户真窗复验 → task verify → 全量门禁 → close → 提交授权。
