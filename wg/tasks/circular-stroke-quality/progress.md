# 圆形描边光栅质量根修 · 进度

## 0. 开工必读

- `plan.md`（D1–D5）；
- 前置：用户真窗报障「圆像多条短直线拼接，内外沿明显、内沿锯齿」。

## 1. 数值定位（T1，已完成）

`wg/raster/software/circle_quality_test.go` 几何实测（S=1，弦高=折线弦中点
对真圆的最大偏差）：

| 圆环 | 旧口径（0.25+w/8） | 新口径（0.25） |
|---|---|---|
| r=6 w=4 | 9 弦 / **0.46px** | 17 弦 / 0.12px |
| r=36 w=6 | 17 弦 / **0.71px** | 33 弦 / 0.18px |
| r=36 w=8 | 17 弦 / **0.71px** | 33 弦 / 0.18px |
| r=120 w=12 | 33 弦 / **0.61px** | 65 弦 / 0.15px |

0.6–0.7px 弦高正是"短直线拼接"观感来源；且 `simplify` 旧口径按 hw/8
（8px 环允许 0.5px）进一步抽稀中心线 → 内沿台阶。

## 2. 根修（T2，已完成）

- `backend.strokePath`：容差 `0.25 + w/8` → **与填充同口径**
  `b.strokeFlattenTolerance(scale) = b.tol/scale`（Skia 语义：线宽不
  影响中心线精度）；新增单点口径函数，测试直接消费（回退必红）。
- `stroke.go`：`strokePolygons` 接收设备容差；`simplify` 偏差 =
  **min(设备容差, hw/8)**——只会比旧口径更严：细线（1px 边框）保持
  逐点精度（`TestCheckboxVisualHoverStates` 像素级断言曾因放宽 0.25
  抓出 checkbox hover 边 AA 变浅 → min 规则修复），粗环收紧到 0.25px。

## 3. 品质 oracle（T3，已完成）

`TestStrokeCircleSagitta`：ri∈{6,36,120}、w∈{1.2..12}，弦高 **≤0.35px**
断言（旧口径 0.46–0.71 必红）；日志同时打印新旧对照（上表）。

## 4. 性能（T4，已完成）

§6A 探针 `TestProbeCircleStroke100`（100 圆环批量，1200×900）：
- 新口径：mount≈24.9ms、失效重绘 best≈23.0ms（阈值 30ms）、稳态 P95≈0
- 旧口径 A/B：inval best≈17.0ms → **+35%**，仍在预算内；真实窗口圆环
  数量少（progress/spinner/环形图个位数），影响可忽略。
- 探针已注册（id `circle-stroke-quality`，covers raster/software 两文件）。

## 5. 待办

- 文档（03-ENGINE §9.1 容差语义、coverage-audit 202 轮）；
- 全量预检 → verify → 门禁（110 窗 + auditsDark 15）→ close；
- 停：用户真窗确认环/弧平滑 + 提交授权。

## 6. 坑

- simplify 的 eps 不能单用设备容差（对细线比旧 hw/8 更松，像素级断言
  会抓）；必须 min 规则。
- 探针 covers 必须含 `raster/software/backend.go`、`stroke.go`
  （requireProbeFor 目录），已注册。

## 7. 兼容性回调（预检实证，重要）

全量预检抓出 4 组 TextArea 滚动 blit **逐像素等价**硬门禁单点差（首帧
焦点环圆角弧 AA 边界 1–2 像素，Δ≈6 级）：源头是 1px 边框描边的展平
相位变化。决定按**分档口径**收敛（契约层像素门禁是既有事实源）：
- 细描边（设备宽 <3px）：**保持历史口径 0.25 + w/8 逐位不变**
  （oracle 增加"细线新旧口径必须逐位一致"断言）；
- 粗描边（≥3px，用户可见的多边形环）：额外容差封顶 0.05px
  （r36/w8 实measure 33 弦、弦高 0.18px，与 0.25 严档等效）。
结果：四组 blit 门禁恢复绿；粗环质量修复保留。

## 8. 用户复验轮：解析 SDF 方案（2026-12-16，最终方案）

用户指出：**不是 200% 专属**，100% 同样有折角/凸起/缺口，200% 更明显；
范围=一切圆/圆角相关图形（滑块圆球/饼图/环形图/进度环/仪表盘/圆角
边框卡片/icon/头像/角标）。问答拍板：**解析 SDF 方案（推荐）**。
§2–§7 的两档展平容差降级为**回退管线兜底**（虚线/复合路径/半透明
描边），圆形主路径改为解析覆盖率。

### 实现

- `render/path.go`：解析形状记录（anaEllipses/anaRRect/anaArc/
  anaSector）+ `Analytic()` 设备无关视图；MoveTo/LineTo/QuadTo/
  CubicTo/Close/Reset/Clone 同步失效/复制。
- `raster/software/analytic.go`：SDF 覆盖率（cov=clamp(0.5−d·S)）、
  椭圆近似距离、圆角矩形精确 SDF、双椭圆环 EvenOdd 差集、扇/环扇
  角内径向解析+角边界 8×8 超采样、圆弧描边 Cap(Butt/Round/Square)
  成员判定；`|d|−hw` 描边；乘裁剪蒙版；半开 clip；负坐标守卫。
  半透明描边（Wave）与虚线/渐变回退原管线。
- `raster/software/analytic_rrect.go`：按行解析跨度（大面性能）：
  外/内边界=「半径±hw 的解析弧」求交；内区整行铺色、边带 SDF；
  蒙版激活时走逐像素解析（`rasterAnalytic`）。
- 组件：progress 弧轨 `AddArcBand`；chart 饼图/环形图 `AddSector`/
  `AddArcBand`。

### oracle 与修复（TestAnalyticCircleQuality）

| 形状 | S=1 | S=1.25 | S=1.5 | S=2 |
|---|---|---|---|---|
| 整环外沿等效半径 | 80.00..80.00 | 99.99..100.00 | 119.99..120.01 | 159.99..160.00 |
| knob(=圆, 半径20) | 20.00..20.19 | 24.94..25.04 | 29.98..30.03 | 39.91..40.08 |

- 接缝闭合：0° 楔 129.0 vs 90° 楔 127.1（同径）。
- 扇形外弧半径偏差 ≤0.6px；面积 168.0 ≈ 期望 167.6（S=1 双确认）。

定位记录：
- 接缝 oracle 负角度 `math.Mod` 未归一化（测试口径修正）；
- spans 描边曾两条 bug：①外/内边界用 fill 边界平移 hw（弧形顶部
  横向延展应随半径，实测面积仅 5/8）→ 改「半径±hw 解析弧」；
  ②跨度内 cf 未钳 1 → 颜色溢出（逐像素 A/B diff 抓出）；
- knob 期望公式设备线宽漏乘 S（测试口径，非实现缺陷——逐像素解析
  S=1 面积 168.0 为准）。

### 待办

- 全量预检 → verify → 门禁（110 窗 + auditsDark 15）→ close；
- 停：用户真窗复验所有圆/圆角（100% 与 200%）+ 提交授权。

### 性能与 Cap 修复（探针实证，2026-12-16）

- 探针首跑挂载 **784ms**（旧 25ms）→ 定位：`arcStrokeCov` 对**弧角外
  像素无快速判零**，整个包围盒（约 76% 像素）全走 8×8 超采样；且
  `end()` 每样本重算 sin/cos。
- 优化链：
  1. 径向快速排除（先判半径再求角度）→ 792ms→45ms；
  2. 端点几何每弧预计算；`wedge`（起止单位向量）用叉积判角内与到
     切界的横向距离（`cutDist`），去掉逐像素 atan2；member 同改；
     环带/圆形改 `sqrt32`；轴对齐 `pixLocal` 快路径；
  3. 圆/圆弧描边按行带扫描 `rasterAnnulusAnalytic`（每行只扫环带窄
     区间，内洞不进循环）；Butt 角外快速拒绝（Round/Square 才查
     端点邻域）；
  4. **Cap 语义根修**：`capTest` 原用径向投影+半平面，Butt 会把
     起点背后整条带（半无限平板）画上（面积 +6%~73%）；改为
     Butt=false、Square 沿**外切向** pt∈[0,hw]、Round 端心距 ≤hw。
- 结果：§6A 探针 `TestProbeCircleStroke100` mount≈18ms、
  失效重绘 best≈14ms（阈值 30ms，优于旧展平 22–23ms）、稳态 P95=0。
- 新增常驻 oracle `TestAnalyticArcCaps`：Butt/Round/Square × 正负
  扫掠/小弧 × S=1/1.5，面积反解误差 ≤0.1%（阈值 1%）。

### 门禁轮修（button-press 判据，2026-12-16）

首轮门禁 audits=109/110：floatbutton「点击 primary 有按压视觉反馈」
按下 active 色占比 0.746 vs hover 基线 0.736（需 +0.02）。根因是判色
容差 40 > Primary(#1677ff) 与 PrimaryActive(#0958d9) 的最大通道差 38
——hover 主色整片被算作 active，比值只剩边缘 AA 差异，解析 SDF 平滑
边缘后差值跌到 0.010。修复：`tplButtonPress` 判色容差 40→**24**
（<38，hover 基线≈0、按下为实心区占比），floatbutton/button/
canvas-editor 三窗复验 failed=0。
