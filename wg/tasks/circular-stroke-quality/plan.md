# 圆形描边光栅质量根修 · 计划

## 用户报障（2026-12-15）

「圆相关的图形都不是完美的圆，像多条短直线拼接；外沿/内沿都明显，内沿
还有锯齿」——典型出现在粗描边环/弧（progress 环、仪表盘、环形图、
spinner、图标圆弧）。

## 根因（已定位，源码事实）

1. `wg/raster/software/backend.go` `strokePath`：
   `tol = b.tol/scale + w/8`（w=设备线宽）。8px 环 → 设备弦高容差
   **1.25px**；r=36 整圆只需 ≈12 条弦 → 明显多边形。填充圆为 0.25 ✓。
2. `wg/raster/software/stroke.go` `simplify(pl, hw)`：按 `hw/8` 再抽稀
   中心线（8px 环允许 0.5px 偏差）→ 内/外沿台阶加剧。
3. 两处均为当年 progress 首帧 4s 的性能换质量（注释在案）；成熟框架
   （Skia）描边与填充同设备容差（~0.25px 弦高），线宽不影响圆心线精度。

## 修法（基座语义，非补丁）

- **D1 描边容差与填充同口径**：`strokePath` 设备弦高容差 = `b.tol/scale`
  （0.25px，S 自适应）；删除 `+ w/8`。
- **D2 simplify 偏差上限 = 设备容差**：不再按 `hw/8`；只抽真共线点
  （偏差 ≤0.25px），曲率点保留。必要时对超长弧做点数预算（按弦高阈值
  自适应的 Douglas-Peucker 近似），但视觉偏差恒 ≤0.25px。
- **D3 性能用算法补偿而非放宽容差**：先量再定——§6A 复测 progress/
  spinner/环形图首帧与稳态；若回退超预算，优化填充/描边管线（如
  setPolys 分桶、dash 快路径），不得回调容差。
- **D4 oracle**：
  - 几何：`circle_quality_test.go`——ri∈{6,36,120}、w∈{1.2,4,8,12}，
    展平折线对真圆的**最大弦高偏差 ≤0.35px**（A/B 旧容差必红）；
  - 像素：真窗/headless 描边环外沿半径按角度采样波动 ≤1px；
  - 现有进度/spinner 审计 spec 全量回归（颜色/几何断言不回归）。
- **D5 回归面**：所有用 AddOval/AddArc/AddCircle 的组件（icon 14 处、
  progress 7、chart 6、display 3、datepicker/cascader 各 1）与
  `fill-solid-run`、`divider-perf-100`、`scroll-blit` 探针；全量门禁
  110 窗 + auditsDark 15。

## 任务表

| ID | 任务 |
|---|---|
| T1 | 数值定位：当前各代表圆环弦数/弦高（几何测量，落 progress） |
| T2 | strokePath 容差统一 + simplify 有界化 |
| T3 | 几何 oracle（含 A/B 必红）+ 像素圆度断言 |
| T4 | §6A 性能复测（progress/spinner/环形；必要时算法补偿） |
| T5 | 文档（03-ENGINE §9.1 描边容差语义、coverage-audit 202 轮）+ 全量门禁 + close |
