# app 示例顶部主题切换 · 进度 / 新会话交接

## 0. 开工必读

1. `plan.md`（D1–D4）；
2. 本文件（WIP 状态、剩余步骤、坑）；
3. 前置：`runtime-zoom-control`（已 reopen 后再次 VERIFIED，tree=b15d8bea，
   **未 close、未提交**）——缩放工具条所在文件即本任务改动点。
4. 用户原话：「给 app 示例，也增加同样的主题切换。在页面上面」——
   "同样的" = 文档页 `doc.themeHeader` 的浅/深 Segmented 语义。

## 1. 已完成（WIP，未提交）

- `wg/examples/internal/launcher/zoombar.go`：
  - 工具条行内右侧加弹性空白 + `widgets.Segmented("浅色","深色")`，
    `HitLabel="theme-mode"`（分段项标签同源继承，不进审计枚举）；
  - `OnChange` → `z.c.SetTheme(theme.FromSeed(appThemeSeed, i==1))` +
    `MarkDirty`（`appThemeSeed = #1677FF`，与 doc 默认 seed 一致）；
  - 选中态按 **背景亮度** 判定（`th.Color.Background.R < 128`）——
    **坑：`theme.FromSeed` 派生暗色的 Name 仍是 "seed"，不能用
    Name=="dark"**。
- `wg/examples/internal/launcher/zoombar_test.go`：headless 真实点击链
  （theme-mode 两分段项 → 深色后底色变暗、切回变回、包装不丢）。
  **已绿**：`go test ./wg/examples/internal/launcher -run TestZoomBarThemeSwitch`。

## 2. 剩余步骤（按序）

1. **§6A 探针补主题切换段**（plan T3）：`wg/internal/gate/probes/zoom_test.go`
   的 `TestProbeZoomSwitch` 末尾加 SetTheme 浅/深切换 best-of-3（阈值
   参考 60ms，与缩放切换同档），打印实测。
2. 全量预检：`go build ./wg/... && go vet ./wg/... &&
   go run ./wg/internal/checkdeps && go test -count=1 ./wg/...`
   （注意：container.go/zoom_test.go 的"用户复验轮修复"已暂存，此轮全量
   测试需在稳定工作区跑，见 §4 纪律）。
3. 真窗快验：`go run ./wg/examples/app --audit`（工具条含主题切换后
   failed=0）；可选 `--theme=dark` 起窗点"浅色"反向验证。
4. 暂存：`git add wg/examples wg/internal/gate/probes wg/tasks wg/gate.probes.json`
   （若改了 covers）。
5. **两个任务都要 verify**（同一棵树）：
   `wg-gate task verify --id runtime-zoom-control`（reopen 后第二次 verify，
   携带"用户复验轮修复"证据）→ `wg-gate task verify --id app-theme-switch`
   → `git add wg/tasks` → `wg-gate run`（~70min，110 窗 + auditsDark 15）
   → 两任务分别 `task close` → `git add wg/tasks`。
6. 文档收口（docs 仓）：03-ENGINE 运行时段末尾补"app 工具条含主题切换
   （theme-mode，FromSeed 保 seed）"一句；examples README app 行补主题
   切换；coverage-audit 第两百零一轮追加一行（含门禁 tree）。
7. **停点**：门禁全绿 + close 后停——等用户真机复验（非 100% 下消息位置 /
   滑块拖动不振荡 / 主题切换）与**本轮提交授权**；不许 push。

## 3. 坑

- 分段项命中标签 = `parent.HitLabel`（Segmented 源码），所以 theme-mode
  的 track 与两个 item 都是该标签；测试用 `Behavior==HitOpaque` 过滤出
  两个 item；审计启发式不枚举该标签，安全。
- 换肤会使整树重建：探针/测试里的 MarkDirty 与 SetTheme 内部置脏重复
  无害（同帧合并）。
- `SetTheme` 会覆盖 `opts.Theme`；app 的 `--theme=dark` 初始与工具条
  选中态自洽（按底色判定）。

## 4. 工作区纪律（本轮踩过）

- **Go 源码/测试一律用 Edit/Write**，禁止 node -e / sed -i 改 .go
  （曾被用户拒绝实证）。
- 门禁运行期间**不改工作区、不并发跑单测/审计**。
- verify 改 task 证据后必须 `git add wg/tasks` 再 run；close 后再次
  `git add wg/tasks` 才提交。
