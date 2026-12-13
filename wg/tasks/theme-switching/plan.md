# theme-switching 计划（示例壳浅/暗切换 + seed 自定义主题 + 暗色抽样回归）

> 立项：2026-12-13。任务 `wg/tasks/theme-switching`（state=NEW）。本文件是唯一
> 实施依据；执行纪律见仓库根 `AGENTS.md` 与 `docs/wg-engine`（验收事实源）。

## 0. 范围（拍板结论）

- 做：P1 示例壳主题切换（含已开浮层跟随）、P2 antd 式 seed 自定义主题 + 预设色、
  P4-B 暗色抽样回归。
- 不做：P3 ConfigProvider 局部作用域主题（用户 2026-12-13 明确不做）、
  locale/componentSize 等 ConfigProvider 其它能力、渐变/图片着色面板的 LCD
  泛化（另一独立议题）。

## 1. 现状（源码核对，2026-12-13）

| 能力 | 现状 | 证据 |
|---|---|---|
| 初始主题 | ✓ `wg.Options.Theme` | `wg/wg.go:77` |
| 运行期切换 | ✓ `Container.SetTheme`：整树重排+重建+重绘、presenter 底色跟随 | `wg/container.go:803` |
| token 表 | ✓ Light/Dark 全键（antd v5 暗色算法，#141414） | `wg/theme/theme.go:409/497` |
| 组件取色纪律 | ✓ 只读 `ctx.ThemeOr()`；doc 壳自身也跟随 | widgets 全量 |
| 示例启动入口 | ✗ launcher 无 `--theme`，固定 `DefaultOptions()` | `launcher/launcher.go:44`、`launcher/app.go:86` |
| 切换 UI | ✗ doc 页头无控件 | `wg/examples/doc/page.go` |
| 已开浮层跟随 | ✗ 浮层为旧主题构建的缓存节点，SetTheme 后不变色直到重开 | 组件 `showCtx`/panel 缓存路径 |
| seed 派生 | ✗ 无：PrimaryHover/Active/InfoBg/ControlOutline 等为手填死值 | `wg/theme/theme.go:415/452/472` |
| 10 级色板/预设色 | ✗ 无 | — |
| 暗色回归 | ✗ 110 窗全浅色；109 个 spec 文件 301 条颜色断言按浅色 token 写死 | `wg/examples/*/spec.json` |
| 引擎冒烟 | ✓ selftest 一处 `SetTheme(dark)` | `wg/selftest_m2.go:123` |

## 2. 设计要点（实施时按此落地；标注★的需开工时与用户确认）

### P1 示例壳切换
- UI 放 doc 页头（标题行右侧）：浅色/暗色 Segmented + 主色色块行（预设色）；
  点击 → `container.SetTheme(...)`（doc 壳已读 `ctx.ThemeOr()`，天然跟随）。
- launcher 增加 `--theme light|dark`（缺省 light）；**audit/selfcheck 模式强制
  light**，防止用户默认暗色污染 spec 像素断言（spec 期望值为浅色 token）。
- ★浮层跟随刷新机制（二选一，开工时确认）：
  A. 容器级主题版本号：`Container.ThemeVersion()`；组件在浮层 `refreshPanel`/
     悬停入口检测版本变化 → 重建面板；实现散在各组件。
  B. 引擎广播：`SetTheme` 时对 overlay.Host 的 entries 标记脏，宿主逐帧比对
     `entry.theme != 当前主题` → 调 `entry.Rebuild()` 重建内容（需 Entry 增加
     Rebuild 闭包或由组件注册）。倾向 B（单点、无 per-widget 改动）。
- 切换代价：整树重建 ≈ 整屏重绘（~14ms 级，一次性）；不得引入持续帧开销。
- 验收：浅↔暗即时切换无残留（窗口底/文字/边框/浮层/阴影/禁用态/半透明色）；
  浮层开着切换立即变；`--theme dark` 可启动；audit 恒浅色。

### P2 自定义主题
- API：`theme.FromSeed(seed geom.Color, dark bool) *Data`（或 `theme.Build(cfg
  theme.Config)`）——antd 算法：seed → 10 级色板（light-1..10 / dark-1..10）
  → mapToken（PrimaryHover/Active、InfoBg、ControlOutline、Borders…）。
- 预设色：antd 预设色板（red/volcano/orange/gold/yellow/lime/green/cyan/blue/
  geekblue/purple/magenta）取 seed 值，点击即换。
- 值级对齐：用本地官方 UMD（`.cache/antd-datepicker` 同款配方）跑
  `theme={{token:{colorPrimary:X}}}` / `algorithm: darkAlgorithm` 取
  `getDesignToken` 对照表，逐 token 断言（rgba 实色等价换算沿用既有约束，
  GDI 文字通道丢 alpha）。
- theme 示例窗改造：浅/暗并排对照 + 自定义 seed 实时预览（色板 1..10 条带 +
  典型组件小样）。
- 验收：同 seed 派生值 = 官方实测（容差 ±1）；改主色 hover/active/浅底/轮廓
  全联动；预设色块点击即换；暗色 preset 走 dark 算法。

### P4-B 暗色抽样回归
- 新增 launcher 模式：`--audit-dark`（或 `--audit --theme dark` 独立报告目录）：
  每窗 dark 打开 + 结构断言（overlay/几何/存在性），不跑颜色断言；
- 关键窗（10~15：button/input/select/table/modal/dropdown/datepicker/
  colorpicker/cascader/collapse/autocomplete/notification/message/tooltip/
  card）追加暗色像素期望（暗色 token 表）；
- 暗色审计单独报告，不并入 110 窗浅色门禁树（避免报告树歧义）；门禁脚本
  加入该步骤并记录退出码。

## 3. 工作分解

- T0 对照表：官方 UMD 取 seed 派生全 token（light/dark 各预设）→ `.cache` 实测表。
- T1 `wg/theme`：palette 算法 + FromSeed + 预设色 + 单测（对照表断言）。
- T2 P1 UI：doc 页头切换控件 + launcher `--theme` + audit 强制浅色。
- T3 浮层跟随刷新（★机制拍板后落地）+ 单测（面板开着 SetTheme 立即变）。
- T4 theme 示例窗改造（浅/暗对照 + seed 实时预览）。
- T5 P4-B：audit-dark 模式 + 关键窗暗色期望 + 报告。
- T6 文档：`01-CHARTER`/`07-*`/README、对齐台账 `antd-parity.md`、
  `coverage-audit.md` 轮次、theme 对齐卡（新建 `alignment-cards/theme.md`）。
- T7 任务收尾：spec 挂接、探针注册（§6A：切换帧耗时 probe）、verify → 全量门禁
  → close → 等提交授权。

## 4. 纪律与坑（前轮实证）

- 全量门禁按 AGENTS：`go build/vet/checkdeps/test` + `wg-diag` 全矩阵 + 110 窗
  `--audit` + §6A；单测不算验收。
- verify 后必须重暂存 `wg/tasks`；探针命令无 shell（禁 `&&`，单条 go test 多包）；
  门禁期间禁并发；后台命令读日志 `GATE_EXIT`（`; echo` 会掩盖退出码）。
- 主题切换=整树重建：组件内不得缓存主题派生的颜色到包级变量；浮层/自绘缓存
  （如 Text 颜色、Paint 指令）必须随重建失效（display list version 由节点签名
  驱动，正常生效——切完必须逐窗复核无旧色残留）。
- 颜色断言全部浅色写死：audit 必须锁浅色主题；dark 断言单独表。
- antd rgba 语义色已换算白底实色等价（GDI 文字通道丢 alpha 的物理约束）；
  seed 派生同步产出两种形态（rgb + 实色等价）。
- 浮层外部点击穿透已是 web 语义（overlay.Host 返回 true），主题控件与浮层
  交互按此验证。
