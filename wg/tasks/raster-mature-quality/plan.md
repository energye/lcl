# 光栅成熟语义收口（设备像素吸附 / 精确面积覆盖率 / 渐变抖动）· 开发计划

> 仓库：`E:\app\workspace\lcl`；基准：Skia（分析式覆盖 / SkFDot6 / 渐变 dither）、
> Chromium Blink（边框设备像素对齐、渐变默认 dither）、WPF（SnapsToDevicePixels）。
>
> 来源：Divider 复验轮「AA vs 吸附」源码审计确认的三处偏差。
> 关联：`wg/scene/paint.go`、`wg/scene/node.go`、`wg/raster/software/{backend,fill}.go`、
> `wg/render/{paint,recorder}.go`、`wg/container.go`、`wg/examples/render-paint`、
> `docs/wg-engine/{03-ENGINE,coverage-audit}.md`。

## 0. 决策（先冻结）

- **D1 设备像素吸附（scale-aware）**：场景仍以 DIP 布局，引入根节点设备
  缩放 `DeviceScale`（容器每帧从 host.Scale()/DPIChanged 写入）。1px 细线
  与 1px 边框按**设备空间整数边界**吸附：边 = round(edge×S)/S，厚度 =
  max(1, round(thick×S))/S；S=1 时公式退化为现有行为（像素零变化，保
  既有断言）。细线 paint extent 与 layout extent 分离（只改绘制，不改布局）。
  **已知边界**：演示presenter 现为 1:1 精确模式，真实 125%/150% 窗口的
  物理 backing 属独立架构项（无 125% 显示环境不可真窗验证），本任务交付
  引擎吸附语义 + 数学契约 oracle，真窗 DPI 呈现登记为 OPEN-01。
- **D2 精确面积覆盖率**：软件光栅折线填充由「8 子扫描线垂直量化 + 水平
  解析」改为 FreeType/stb 语义的**面积+覆盖双缓冲**精确覆盖率（16.16 定
  点，面积/覆盖各 uint16；nonzero 与 evenodd 双规则）。覆盖率单位改为
  0..255（满覆盖 255），删除 subSamples 除法；蒙版乘法/渐变逐像素/实心段
  快路径保持。A/B：随机多边形 vs 64× 超采样参考逐像素 ≤1 级；浅斜边
  单调性；evenodd 洞；蒙版；`disableSolidRun` 等价；性能不回退（§6A）。
- **D3 渐变抖动**：Blink 语义——屏幕渐变默认 4×4 Bayer 抖动（振幅 1 个
  8bit 级），提供全局 A/B 关闭（`render.SetDither(false)`，仅测试/打印）。
  抖动在**浮点通道量化前**施加（新增 `Shader.SampleD(t, x, y)`）；
  三处采样点（fillRect/shader、fillRectMasked、fill 逐像素）接入设备
  像素坐标。oracle：10 级灰阶渐变带内「最长同值游程」与级数（无抖动
  时游程长、抖动后 ≤2~3 且级数≥带长/3）。

## 1. 任务表

| ID | 任务 | 产出 |
|---|---|---|
| T0 | 基线审计与计划 | 本文件；官方语义出处（Skia/Blink 源码注释） |
| T1 | 渐变抖动 | `render.SampleD`、software 三采样点、oracle |
| T2 | 精确面积覆盖率 | `raster/software/fill.go` 重写覆盖率生成、oracle/bench |
| T3 | 设备像素吸附 | `scene.DeviceScale`、hairline/边框吸附、契约测试 |
| T4 | §6A 与性能 | fill/present 探针数字 |
| T5 | 文档 | 03-ENGINE §9、coverage-audit 199 轮 |
| T6 | 全量门禁 | 110 窗（含 auditsDark 15）、四目标、task close |

## 2. 明确不做 / 已知差异

- 真窗 HiDPI 物理 backing（presenter 全局缩放矩阵 + 审计坐标映射）不在
  本任务：无 125%/150% 显示环境不可验证，登记 OPEN-01，拍板后再立项。
- 渐变抖动振幅固定 1 级（Blink 同档）；不做多档可调。
- 精确面积仅覆盖折线（含展平后的曲线）；conic 解析覆盖不在本任务
  （Skia 对 conic 亦回退采样路径）。
