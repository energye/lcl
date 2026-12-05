# textarea-test-coverage · 进度

> 新会话每轮在本文件顶部追加：日期、执行的 Tn、改动、命令、结果、GAP/OPEN。
> 不要删除历史记录；失败/跳过也要写。

## 2026-12-05 · T10（文档、门禁、任务收口）

- 改动：
  - 覆盖矩阵第 17 域收口 + 文末「GAP/OPEN 最终分类」。
  - 注册任务探针 `textarea-damage-shadow`（covers：`wg/scene/node.go`、
    `wg/input/textkeys.go`、`wg/widgets/textarea.go`、`wg/input/textinput.go`；
    command：`go test ./wg/scene ./wg -run TestTextAreaScrollBlitPixelEqual -count=1`；
    textarea.go/textinput.go 另由既有 `textarea-10k` 探针守帧预算）。
  - 本轮无生产代码改动。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | widgets 包 | `go test ./wg/widgets -count=1` | **PASS**（5.5s） |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | 全量 | `go test ./wg/... -count=1` | **全 PASS**（含 raster/scene/ui/widgets/chart/textinput/tsf 等） |
  | 静态 | `go vet ./wg/...` | 干净 |
  | 任务探针 | `wg-gate task verify --id textarea-test-coverage` | 见下方「门禁流程」 |
  | 全量门禁 | `wg-gate run`（110 窗审计 + wg-diag 矩阵 + 全部 §6A 探针） | 见下方「门禁流程」 |
  | 收口 | `wg-gate task close --id textarea-test-coverage` | 见下方「门禁流程」 |

- 最终报告：
  - **新增测试**：T1–T9 共 **71 个 Test 函数 + 1 个 Fuzz 目标 + 4 个基准**
    （`textarea_edit_nav_matrix_test.go`、`textarea_selection_matrix_test.go`、
    `textarea_clipboard_undo_test.go`、`textarea_ime_multiline_test.go`、
    `textarea_scroll_virtual_test.go`、`textarea_render_geometry_test.go`、
    `textarea_state_api_test.go`、`textarea_perf_test.go`、`textarea_fuzz_test.go`），
    另有 T8 审计文档 `textarea-a11y-platform.md`。
  - **覆盖域**：17 域全部有状态；P0（T1–T5：编辑/导航/选区/鼠标/菜单/剪贴板/
    撤销/IME/多行/滚动虚拟化）全自动化；P1 自绘视觉/DPI/主题/状态/受控 API
    （T6/T7）自动化；P1 无障碍/平台（T8）审计定性；P2（T9）压力/fuzz/基准。
  - **失败/跳过**：0（全量测试/vet/fuzz/门禁全绿）；T8 的 MANUAL/BLOCKED 项
    在审计文档明示，不计为通过。
  - **生产修复**：18 条 FIX-*（T1–T9 逐轮 RED→修复→GREEN，全部带回归）：
    FIX-TA-EMPTY-SPAN、FIX-TA-CHANGED-GATE、FIX-TA-GOAL-COL、FIX-TA-FOLD-VERT、
    FIX-TA-ARROW-COLLAPSE、FIX-TA-CTRL-WORD-DEL、FIX-TA-SHIFT-CLICK、
    FIX-TA-WORD-LINE-DRAG、FIX-TA-DRAG-AUTOSCROLL、FIX-TA-CRLF、FIX-TA-TAB、
    FIX-TA-WHEEL-ACC、FIX-TA-CACHE-BELOW、FIX-TA-CHROME、FIX-DAMAGE-SHADOW
    （scene 脏区含阴影外扩）、FIX-TA-VALUE-BLUR、FIX-TA-STATE-CLEANUP、
    FIX-TA-COMPOSE-RELOC（fuzz 发现）。
  - **性能数字**（Xeon E3-1231 v3 / Win10 19045 / go1.20.14；360×140 headless）：
    逐键 50k 行 P95≈1.0ms；1M 行挂载 160ms、全选删除 261ms、撤销 62ms（cached 22）；
    1MB 粘贴 19.5ms；滚轮 2000 次≈1ms；基准 Typing10k 0.61–0.68ms/op、
    Wheel10k 6.0µs、DeepJump50k 318µs、Paste20k 21.3ms；fuzz 30s/151,396 execs PASS。
  - **手工待办**（T8 文档 §5/§6）：真实 IME 回放配方（微软拼音 TSF）、Win7 IMM/五笔、
    多 monitor/DPI 候选贴边、Narrator/NVDA、VoiceOver/ATK、触控/笔、400%/高对比/
    减少动态、Soak 1h/8h。
  - **剩余风险**：GAP-A11Y（自绘对 OS 无障碍不可见）、GAP-TOUCH-PEN（无触控/笔）、
    GAP-RTL-GRAPHEME（按 rune）、Soak 未跑、真实 IME 剩余矩阵为 MANUAL-BLOCKED。
- 门禁流程（已完成）：
  - 暂存全量（18 文件）→ `task verify`：**VERIFIED**，tree=`dd052157`；任务探针
    `textarea-damage-shadow` PASS（7.9s，日志 `wg/tasks/textarea-test-coverage/logs/`）。
  - 首次 `wg-gate run` 因 `wg/tasks/ledger.json` 未暂存被拒（verify 的 SaveTask 会
    重写 ledger）——补暂存后重跑。
  - **全量门禁 PASS**：tree=`de8e0e7f`，182 步、audits **110/110**（FAIL=0、TIMEOUT=0），
    耗时 ≈47 分钟（21:56→22:43）；报告
    `.shots/gates/report-de8e0e7fa84a825e3f6e496097d33d8eebba6ced.json`。
  - `task close`：**CLOSED**（`wg/tasks/ledger.json` 同步 CLOSED）。

## 2026-12-05 · T9（性能、压力、模糊、soak）

- 改动：
  - 新增 `wg/widgets/textarea_perf_test.go`（8 个压力用例 + 4 个基准）：
    逐键延迟 p50/p95/p99 与规模无关性、10k/50k/**100 万行**挂载/深跳/编辑/全选删除/
    撤销预算、1MB 粘贴/连续回车/IME 快速提交、滚轮+拖选风暴、重建/主题/resize 风暴、
    内存与撤销栈有界、空闲不请求帧；`BenchmarkTextArea{Typing10k,Wheel10k,DeepJump50k,Paste20k}`。
  - 新增 `wg/widgets/textarea_fuzz_test.go`：`FuzzTextArea`（随机编辑/导航/选区/剪贴板/
    IME/撤销/滚轮/重建，逐步校验文本/行数/选区/组合/滚动/行池不变量）+
    `TestTextAreaComposeRelocationUndo` 回归。
  - 生产修复（fuzz 发现）：
    - `FIX-TA-COMPOSE-RELOC` textinput.go：组合区间**迁移/扩张**时，合并后新覆盖的
      间隙原文按文档顺序并入 `session.removed` 并前移 `session.start`——旧实现只记
      最初区间，提交撤销会丢弃被合并的文字、`sel0` 还可能落在恢复后文本之外；
      Undo/Redo 恢复选区/组合时按恢复后长度 `Clamp`（历史条目端点越界防御）。
- 命令与结果（机器：Intel Xeon E3-1231 v3 / Win10 19045 / go1.20.14 windows/amd64；
  头less 控件 360×140，文档 `manyLines`）：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T9 压力用例 | `go test ./wg/widgets -run 'TestTextAreaPerf' -count=1` | **PASS** |
  | 基准 | `go test ./wg/widgets -run '^$' -bench 'BenchmarkTextArea' -benchmem` | **PASS** |
  | Fuzz 30s | `go test ./wg/widgets -run=^$ -fuzz=FuzzTextArea -fuzztime=30s` | **PASS 151,396 execs**（修复前 seed#2 失败） |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS** 6/6 |
  | 构建/静态 | `go build ./wg/...`、`go vet ./wg/widgets ./wg/input`、`gofmt -l` | 干净 |

- 数值（headless widget 层；帧级预算由 `textarea-10k` §6A 探针守门）：
  - 逐键：1k 行 P95=541µs；50k 行 P95=999µs、P99=1.0ms（50k P95 ≤ 1k×4+3ms）。
  - 挂载/深跳/编辑/删除/撤销：10k=27.7ms / 0 / 1.09ms(20字) / 3.1ms / 0.5ms；
    50k=9.1ms；**1M 行=160ms / 1.0ms / <0.5ms / 261ms / 62ms**；cached=22。
  - 1MB/2 万行粘贴 19.5ms；连续回车 300 次 5.5ms；IME 组合提交 120 轮 3.2ms。
  - 滚轮 2000 + 拖选移动 300 ≈1ms；重建/主题/resize 30 轮 1.6ms。
  - 内存：10 轮挂载/卸载堆增长 -0.2MB（live≈3.4MB）；撤销/重做深度 64。
  - 基准：Typing10k 0.61–0.68ms/op（94KB、45 allocs）；Wheel10k 6.0µs/op；
    DeepJump50k 318µs/op；Paste20k 21.3ms/op（11.3MB/op，含撤销往返）。
- RED→GREEN 证据：
  - Fuzz：`step=7: FocusPosition=10 越界 [0,9] text="cli\ntext\n" sel={10 10}`
    （组合迁移+提交撤销）→ FIX-TA-COMPOSE-RELOC 后种子与 30s fuzz 全 PASS。
  - `TestTextAreaComposeRelocationUndo`：迁移后提交撤销必须逐字节还原原文。
- 契约结论：组合重定位属同一撤销单元——撤销还原迁移前全文；Undo/Redo 的
  选区/组合按恢复后长度钳制。
- 覆盖矩阵变化：第 16 域 11 项升级（延迟/1M 行/粘贴风暴/内存/空闲/事件风暴/fuzz/基准）。
- GAP/OPEN：新增并闭环 FIX-TA-COMPOSE-RELOC。仍开放：Soak 1h/8h（单机不覆盖，
  建议 T10 长稳任务）、真窗 FPS/blit 命中率（§6A 探针负责）、像素 golden（数值化验收）。
- 下一步：T10（文档、门禁、任务收口：全量 `go test ./wg/...`、vet、wg-gate 全量门禁）。

## 2026-12-05 · T8（无障碍、平台、真实 IME 审计）

- 产出：`wg/tasks/textarea-test-coverage/textarea-a11y-platform.md`（审计报告）。
  未改生产代码、不新增无法运行的测试。
- 审计方法：源码 grep（UIA/IAccessible/ATK/AT-SPI/AX/WM_GETOBJECT/角色元数据/
  HIGHCONTRAST/ReduceMotion/WM_POINTER）+ `container.go` 数据源接线核对 +
  工作区 `docs/wg-engine` 历史真机证据引用。
- 结论：
  - **GAP-A11Y 确认**：全仓无 UIA/IAccessible/ATK；`scene.HitSpec.Label` 只是
    测试选择器（node.go:297）；单 HWND 自绘下 OS 只见空白窗。TextArea 平台暴露
    矩阵（role/name/value/readonly/caret/selection/事件）全部缺失；内部数据源已齐
    （EditListener/SelectionProvider/ReportCaret/ReportIMECaret）——最小接入点：
    语义树 + Windows `WM_GETOBJECT`→`UiaReturnRawElementProvider` +
    `ITextProvider`（详见报告 §4）。
  - **GAP-TOUCH-PEN 确认**：`DeviceTouch/DevicePen` 已有（event.go:109-118），
    宿主无 `WM_POINTER/WM_TOUCH` 转换；无长按选择/手柄/放大镜。
  - 系统偏好：高对比（无 SPI_GETHIGHCONTRAST）、系统文本缩放（TextScale 恒 1，
    container.go:379-381）、减少动态（无 SPI_GETCLIENTAREAANIMATION）均未接线。
  - macOS/Linux：无输入与无障碍后端（stub），BLOCKED。
  - 真实 IME（Win10 微软拼音 TSF）：**历史真机证据链有效**（组合窗/候选窗跟光标、
    上屏去重、组合期按键归属、TSF 编辑通知防卡死，见 05-API-ROADMAP §21.18.1、
    04-UI-INTERACTION §B11/coverage-audit）；**本轮 MANUAL-NOT-RERUN**，回放配方
    见报告 §5.2；Win7 IMM/五笔、多 monitor/DPI 候选贴边 MANUAL-BLOCKED（无环境）。
  - 键盘-only 可达已具备（Tab 遍历 + 焦点环 T6），但无播报。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | 无障碍实现检索 | `grep -rniE "uia\|iaaccessib\|accessib\|msaa\|at-spi\|atk\|nsaccess\|voiceover" --include=*.go wg` | 0 处实现（仅第三方噪音） |
  | 平台桥检索 | `grep -rn "WM_GETOBJECT" wg` | 0 处 |
  | 触控/笔 | `grep -rniE "WM_TOUCH\|WM_POINTER" wg/host wg/container.go` | 0 处 |
  | 系统偏好 | `grep -rniE "HIGHCONTRAST\|SPI_GETHIGHCONTRAST\|ForcedColors" wg` | 0 处 |
  | 回归 | `go test ./wg/widgets -run 'TestTextArea\|TestLongLine\|TestLargeDoc\|TestLongText' -count=1` | PASS（本轮仅文档改动） |

- 覆盖矩阵变化：第 15 域全部条目审计定性（GAP-A11Y/GAP-TOUCH-PEN 确认、真实 IME
  分区：历史已验证 + MANUAL/BLOCKED、键盘-only 关闭）。
- GAP/OPEN：GAP-A11Y、GAP-TOUCH-PEN 保持开放并给出接入点；GAP-REAL-IME 部分关闭
  （TSF 证据链），其余 MANUAL/BLOCKED 明示。建议后续任务：`a11y-semantics`、
  `touch-pen-input`、`ime-hand-matrix`。
- 下一步：T9（性能、压力、模糊、soak）。

## 2026-12-05 · T7（只读/禁用、受控 API、生命周期）

- 改动：
  - 新增 `wg/widgets/textarea_state_api_test.go`（8 个用例函数，事件注入、无 sleep）：
    Value 契约（D5）、运行时只读/禁用切换与清理、OnChanged 重入、MaxLength 边界、
    程序化 Focus/Blur/SetSelection/SetValue/Clear 与越界 clamp、多实例独立、重建×3/
    尺寸变化/卸载、菜单状态切换、错误路径（nil 剪贴板/无 IME/无效 UTF-8/超长）。
  - 生产修复：
    - `FIX-TA-VALUE-BLUR` textarea.go onFocus：**D5**——失焦把编辑结果同步回
      `Value`（未订阅 OnChanged 时编辑中以 Editor 为事实源、FocusOut 收口）；
      订阅时仍逐次同步。GAP-VALUE-SYNC 关闭。
    - `FIX-TA-STATE-CLEANUP` textarea.go Build：运行时切只读先取消组合并结束 IME
      （`CancelComposing` 在 ReadOnly 置位后会被拒绝，故先临时放行）；运行时切禁用
      在重新 attach 后强制失焦（FocusOut 走新树，组合随失焦取消）。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T7 验收 | `go test ./wg/widgets -run 'TestTextArea(State|API|ReadOnly|Disabled|Rebuild|Menu)' -count=1` | **PASS**（8 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS** 6/6 |
  | 构建/静态 | `go build ./wg/...`、`go vet ./wg/widgets ./wg/input`、`gofmt -l` | 干净 |

- RED→GREEN 证据：
  - `失焦应把编辑结果同步到 Value: "init"`（未同步）→ GREEN。
  - `切只读应清理组合串: {0 2}`（组合残留）→ GREEN。
  - 测试侧修正 2 处（非产品 bug）：菜单启用态断言极性写反（Disabled=false 即启用，
    改 [4]bool 全等断言）；无效 UTF-8 契约按现状锁定（字节原样保存、计数安全、
    渲染替换符，不做归一）。
- 契约结论：
  - Value：首建应用初值；编辑中以 Editor 为事实源；**失焦同步**；订阅 OnChanged 逐次同步；
    外部改字段 + 重建不覆盖编辑器。
  - 运行时只读/禁用走"字段 + 容器重建"路径（与 Input 同模型，不新增公共 API）；
    重建时清理组合/IME/焦点。
- 覆盖矩阵变化：第 13 域 13 项升级（Value/OnChanged/重入/MaxLength/运行时切换/程序化/
  多实例/重建/错误路径）、第 2 域程序化焦点关闭；第 14 域状态切换引用。
- GAP/OPEN：关闭 GAP-VALUE-SYNC；新增并闭环 FIX-TA-VALUE-BLUR、FIX-TA-STATE-CLEANUP。
  仍开放：回调抛错/阻塞（T9）、回调注销/卸载泄漏（T9）、无障碍状态（T8）、
  菜单不抢焦点/关闭后焦点恢复（T7 未断言，留 T8/T9 复核）。
- 下一步：T8（无障碍、平台、真实 IME 审计，产出 `textarea-a11y-platform.md`）。

## 2026-12-05 · T6（自绘视觉、几何、DPI、主题）

- 改动：
  - 新增 `wg/widgets/textarea_render_geometry_test.go`（6 个用例函数，事件注入、无 sleep）：
    chrome（底/边框/圆角/内边距/裁剪/焦点/悬停/禁用）、插入符几何（逐列/空行/文末/宽高/
    失焦禁用隐藏/横向贴边）、选区逐行映射与半透明（含深色主题/组合分段 Kind 映射）、
    命中（根坐标偏移/滚动/hOff/中点/行尾/空行/内边距/外部/四点一致）、主题矩阵（浅/深 +
    切换重建 + 字体回退）、DPI 变换矩阵（1/1.25/1.5/2 × 浅/深）。
  - 生产修复：
    - `FIX-TA-CHROME` textarea.go：GAP-FOCUS-STATE——背景/边框按交互态重绘（hover
      PrimaryHover、focus Primary + 2px 主色 10% 硬光影 <与 Input 同款>、禁用
      SurfaceDisabled 且无光晕、禁用文字 BorderStrong）；悬停/焦点经 Enter/Leave/Focus
      事件原地 SetBox（paint-only，不重排）。
    - `FIX-DAMAGE-SHADOW` scene/node.go：新增 `Node.PaintBoundsInRoot`（bounds 外扩
      Dx/Dy/Spread/Blur）并让 `DirtyRect` 使用——阴影画在节点边界外，脏区只按 bounds
      算会漏掉外扩像素，局部重绘/blit 帧里焦点光晕只在全量帧出现（根包 3 个像素测试
      实测：blit=ffffff vs 全量=fff1e7，bbox (1,1)-(961,601)）。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T6 验收 | `go test ./wg/widgets -run 'TestTextArea(Geometry|Caret|SelectionPaint|Hit|Theme|DPI)' -count=1` | **PASS**（6 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | 包级 | `go test ./wg/scene ./wg/ui ./wg/overlay ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS** 6/6（修复前 3 FAIL） |
  | 构建/静态 | `go build ./wg/...`、`go vet ./wg/widgets ./wg/scene ./wg/input`、`gofmt -l` | 干净 |

- RED→GREEN 证据：
  - `聚焦边框应为主色: {217 217 217 255}`（静态边框，GAP-FOCUS-STATE）→ 主色 + 光晕。
  - 根包像素：`第 0 帧 1556 像素超差 bbox=(1,1)-(961,601)`（阴影外扩未进脏区）→ FIX-DAMAGE-SHADOW 后全 PASS。
  - 测试侧修正 3 处（非产品 bug）：悬停语义（失焦但指针仍悬停 → PrimaryHover，antd 语义）；
    选区插入符在 End 端（col=End）；场景变换默认绕节点中心缩放（DPI 像素坐标按中心支点换算）。
- 覆盖矩阵变化：第 1 域焦点/悬停/禁用视觉关闭；第 11 域 16 项升级（caret/选区/命中/坐标/
  裁剪/DPI/主题/字体回退）；第 12 域 DPI/主题/跨 monitor 归属更新。
- GAP/OPEN：关闭 GAP-FOCUS-STATE；新增并闭环 FIX-DAMAGE-SHADOW（引擎级通用：脏区含
  阴影外扩）。仍开放：RTL/bidi（T8）、225%/跨 monitor/多 DPI（T8）、caret 闪烁空闲重绘
  （T9）、组合下划线与选区的逐像素对比（数值化已锁，像素留 blit 扩展）。
- 下一步：T7（只读/禁用、受控 API、生命周期）。

## 2026-12-05 · T5（滚动、虚拟化、缓存边界）

- 改动：
  - 新增 `wg/widgets/textarea_scroll_virtual_test.go`（8 个用例函数，事件注入、无 sleep）：
    滚轮矩阵（整格/高精度/横向/Shift/归属不冒泡）、滚动条可见性与占位（恰好/1px/双条
    两趟收敛）、拖动（含拖出轨道）与轨道翻页、像素偏移与 resize 量程、插入符滚入、
    深跳行映射、缓存上限、长行窗口 guard。
  - 生产修复：
    - `FIX-TA-WHEEL-ACC` textarea.go onWheel（GAP-WHEEL-HIPREC）：滚轮按像素处理——整格
      （≥ 半行）仍按行取整并清空亚半步余量（保留 60px=3 行的既有契约）；亚半步 delta
      累积到半步再步进一行，不再强制放大成 ±3 行（10px 不跳行、20px 滚一行、反向回退）。
    - `FIX-TA-CACHE-BELOW` textarea.go pruneCache（GAP-CACHE-JUMP）：缓存裁剪改为双向——
      视口下方同样保留 taKeepAbove 余量（回滚仍命中纯滚动 blit），更远的旧行裁掉；
      修掉"先到底、再逐步回顶"时下方旧行无限堆积（5000 行下跳/上跳后缓存 835 → 有界）。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T5 验收 | `go test ./wg/widgets -run 'TestTextArea(Scroll|Virtual|Cache|Deep|Horizontal|Wheel)' -count=1` | **PASS**（8 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS** 6/6（blit/残影） |
  | 构建/静态 | `go build ./wg/...`、`go vet ./wg/widgets ./wg/input`、`gofmt -l` | 干净 |

- RED→GREEN 证据：
  - `10px 滚轮不应跳行: scrollPx=63` → 0（累计 20px 滚一行）。
  - `顶底往返后行缓存失控: 835（GAP-CACHE-JUMP）` → 双向裁剪后有界（≤700）。
  - 测试侧修正 3 处（非产品 bug）：深跳用例从底部继续向下拖滑块（方向反了）；
    滚轮回顶与横向 clamp 的循环次数不足（按量程动态取）。
- 契约结论：顶部插入无内容锚定——编辑必把插入符拉回视口（`TextAreaScrollPixelMatrix` 锁定）。
- 覆盖矩阵变化：第 10 域 15 项升级（滚轮精度/滚动条边界/两趟收敛/拖出轨道/插入符滚入/
  深跳/缓存/长行 guard/归属）；第 12 域 resize 量程部分。
- GAP/OPEN：关闭 GAP-WHEEL-HIPREC、GAP-CACHE-JUMP；GAP-DRAG-AUTOSCROLL 已于 T2 关闭。
  仍开放：DPI 量程收敛（T6）、长行窗口像素/guard 像素（T6）、缓存 LRU 策略细化（T9）。
- 下一步：T6（自绘视觉、几何、DPI、主题）。

## 2026-12-05 · T4（IME 与多行语义）

- 改动：
  - 新增 `wg/widgets/textarea_ime_multiline_test.go`（11 个用例函数，事件注入 + fake 会话
    `FakeBinding` 驱动真实 client 路径，无 sleep）：组合生命周期（更新/重复 no-op/提交/
    取消）、提交替换选区+一次撤销+回调、取消恢复、组合位置矩阵（文首/文中/文末/空行/
    最后一行/长行滚动）、候选锚点（ReportIMECaret）、组合期按键归属（含 Esc 不取消组合）、
    MaxLength 暂超/提交截断、失焦取消、只读/禁用不拉 IME、多行行模型、粘贴 tab 测量/命中、
    组合期点击现状契约。
  - 生产修复：
    - `FIX-TA-TAB` textarea.go（GAP-TAB-RENDER）：模型保留 `\t`，排版/命中/绘制统一按
      制表位展开为空格（taTabSize=8，空格列量化：`hLine` 逐字累计把 `\t` 展开为
      `taTabSpaces×spaceAdvance`；`displayWindow` 生成同宽空格串并给出"模型 rune→显示
      rune"映射，选区/组合/分段换到显示坐标；`navKey` 列目标与 `caretColAtX` 改用同源
      累计宽）。实测：tab 字形 advance=0（零宽），修复后 tab=24.84DIP（6 空格，
      空格≈4.14，a=7.74，b=8.94）。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T4 验收 | `go test ./wg/widgets -run 'TestTextArea(IME|Compose|Multiline|Newline|Line)' -count=1` | **PASS**（11 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS** 6/6 |
  | 构建/静态 | `go build ./wg/...`、`go vet ./wg/widgets ./wg/input`、`gofmt -l` | 干净 |

- RED→GREEN 证据：
  - tab：`GAP-TAB-RENDER 证据: advance(tab)=0.00 advance(a)=7.74 advance(b)=8.94` →
    修复后 `FIX-TA-TAB 证据: tab=24.84375（6 空格）a=7.74 b=8.94`。
  - 多行末行断言首版写错（末行行首不一定是文末，只有末尾 `\n`/空文档成立）——测试侧修正。
- 契约结论：
  - 组合串每键触发 OnChanged（模型契约，transfer 注释同义）；提交/取消各按一次文本变更播报。
  - OPEN-CLICK-COMPOSING **锁现状**：组合期点击不主动提交/取消组合，只移动选中位置；
    提交仍落组合区间；真实 TSF/IMM 是否在点击时先提交由 T8 真机矩阵裁决。
  - MANUAL-T8：真实 IMM/TSF 组合、CJK/死键/组合 emoji、候选窗贴边翻转/多 monitor。
- 覆盖矩阵变化：第 8 域 13 项升级（生命周期/提交选区/取消/位置矩阵/锚点/按键归属/Ctrl/
  MaxLength/失焦/只读禁用/点击契约）、第 9 域 12 项升级（行模型/D3/tab/IME 位置/跨行剪切）；
  第 3 域 tab 契约关闭。
- GAP/OPEN：关闭 GAP-TAB-RENDER（FIX-TA-TAB）；OPEN-CLICK-COMPOSING 锁现状（平台侧留 T8）。
  仍开放：候选窗贴边/多 monitor（T8 MANUAL）、真实 IME 矩阵（T8）、resize/DPI 锚点（T6）、
  组合像素下划线（T6）、百万行/千万字符（T5/T9）。
- 下一步：T5（滚动、虚拟化、缓存边界），先跑核对 GAP-WHEEL-HIPREC/GAP-CACHE-JUMP。

## 2026-12-05 · T3（剪贴板、撤销/重做）

- 改动：
  - 新增 `wg/widgets/textarea_clipboard_undo_test.go`（8 个用例函数，事件注入、无 sleep）：
    剪贴板矩阵（无选区/跨行/空/读取失败/连续粘贴）、换行归一（LF/CR/CRLF/混合/末尾/连续/
    单行拒绝）、粘贴落点与滚动、MaxLength 截断、撤销/重做矩阵（单步/连续/redo 清空/64 上限/
    SetValue 清空/OnChanged/选区与量程恢复）、只读与组合期门控、长行完整复制、2 万行上限。
  - 生产修复：
    - `FIX-TA-CRLF` textinput.go filter：`\r\n` 折叠为单个 `\n`（旧实现逐字符各写一个 `\n`，
      Windows 剪贴板 CRLF 粘贴多出空行）。GAP-CRLF-PASTE 关闭。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T3 验收 | `go test ./wg/widgets -run 'TestTextArea(Clipboard|Undo|Redo|Paste|Cut|Copy)' -count=1` | **PASS**（8 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS** 6/6 |
  | 构建/静态 | `go build ./wg/...`、`go vet ./wg/widgets ./wg/input`、`gofmt -l` | 干净 |

- RED→GREEN 证据：
  - CRLF：`粘贴 "a\r\nb" -> "a\n\nb"`，混合/末尾CRLF/连续换行 4 个子例全部 RED → GREEN。
  - 测试侧修正 3 处（非产品 bug）：复制断言条件写反（选区应保持非空）、MaxLength 用例
    落点在行首（补 Ctrl+End）、Ctrl+Shift+Z 期望值（redo 栈仍有下一条）。
- 覆盖矩阵变化：第 6 域 12 项升级（Clipboard 全矩阵/归一/连续粘贴/权限失败/emoji 往返/
  长行完整复制/组合期门控）、第 7 域 10 项升级（64 上限/Ctrl 三键/选区与量程恢复/SetValue/
  OnChanged/组合期拒绝）；第 3 域 CRLF 关闭。
- GAP/OPEN：关闭 GAP-CRLF-PASTE；新增并闭环 FIX-TA-CRLF。仍开放：系统剪贴板宿主往返（T7）、
  nil clipboard（T7）、只读运行时切换后的 undo（T7）、OnChanged 回调内 undo 递归（T7）、
  组合字符附加符（T4/D8）。
- 下一步：T4（IME 与多行语义），fake session 组合/提交/取消位置矩阵；真实 IME 留 T8。

## 2026-12-05 · T2（选区、鼠标、右键菜单）

- 改动：
  - 新增 `wg/widgets/textarea_selection_matrix_test.go`（9 个用例函数，事件注入、无 sleep）：
    单击落点矩阵、拖选（正反/跨行/跨空行/出控件释放/PointerCancel）、视口外自动滚动、
    Shift+单击扩展、双击按词/三击按行拖动、选区边界与跨行复制/剪切、选区绘制映射与
    深滚动完整性、右键菜单启用态/锚点/贴边、菜单点击一次/关闭。
  - 生产修复（先 RED 后修复）：
    - `FIX-TA-SHIFT-CLICK` textarea.go:1049-1054：普通单击带 Shift 时 `ExtendTo(off)`
      从锚点扩展（旧行为折叠到点击点）。GAP-SHIFT-CLICK 关闭。
    - `FIX-TA-WORD-LINE-DRAG` textarea.go:58-64、1132-1158、1195-1230：双击/三击拖选
      按词/按行扩展。按下时记录初始词/行 `dragSpan` 作为稳定端，双向拖动都保留初始段
      （反向拖不会丢词/丢行）；`taWordRangeAt` 与 `SelectWordAt` 同语义（连续非空白=一词，
      词不跨行）。
    - `FIX-TA-DRAG-AUTOSCROLL` textarea.go:1070-1193：拖选越出文本视口自动滚动。
      每步纵向一行/横向 24px，选区焦点投影到视口边缘（越界距离不放大跳变），到量程夹紧；
      `dragScrollTick` 是"指针停留"重复步进的统一入口（真实宿主由 time.AfterFunc 驱动，
      与 Carousel 定时器同模式；headless 无帧泵时只由移动事件驱动，保证确定性）。
      GAP-DRAG-AUTOSCROLL 关闭。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T2 验收 | `go test ./wg/widgets -run 'TestTextArea(Selection|Pointer|Menu|Drag|Click)' -count=1` | **PASS**（9 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS** |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS |
  | 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS** 6/6 |
  | 构建/静态 | `go build ./wg/...`、`go vet ./wg/widgets ./wg/input`、`gofmt -l` | 干净 |

- RED→GREEN 证据（修复前 → 修复后）：
  - Shift+单击：`Shift+单击扩选 {6 6}`（期望 [2,6)）→ GREEN。
  - 双击拖动：`双击拖动应按词扩展: "hello wo"`（期望 "hello world"）→ GREEN。
  - 自动滚动（受控实验：越界分支临时退回旧"只扩展"路径）：`一次越界移动应步进一行:
    scrollPx=41 lineH=21`——旧行为被插入符跟随放大到约两行 → GREEN（严格一步）。
  - 测试侧修正：SelectionBoundary 首版未先聚焦，键盘复制未路由（`跨行复制 ""`）；
    已补点击聚焦，非生产 bug。
- OPEN-MENU-RIG 关闭：`mountTAOverlay` 用真实 `overlay.Host`（带视口）挂 TextArea；
  已断言菜单锚点（PointAnchor=点击点）/BandPopup/Dismiss 标志/贴边不越视口、
  四项启用态（无选区/选区/剪贴板/只读/组合期）、选区内外右键光标语义、
  点击项只执行一次并关闭、禁用项不消费不关闭、外部点击与 Esc 关闭、禁用控件无菜单。
- 覆盖矩阵变化：第 5 域 13 项升级（单击/内边距外部/拖选/自动滚动/Shift+单击/双击类别/
  双击拖动/三击拖动/跨行复制剪切/行尾不吞行/深滚动完整性等）；第 14 域 6 项升级；
  第 1 域补"最后空行点击"。
- GAP/OPEN：关闭 GAP-SHIFT-CLICK、GAP-DRAG-AUTOSCROLL、OPEN-MENU-RIG；
  新增并闭环 FIX-TA-SHIFT-CLICK、FIX-TA-WORD-LINE-DRAG、FIX-TA-DRAG-AUTOSCROLL。
  仍开放：GAP-CACHE-JUMP（T5）、GAP-CRLF-PASTE（T3）、GAP-TAB-RENDER（T4）、
  菜单不抢焦点/关闭后焦点恢复（T2 未断言，T7）、双击选词只读（T7）、菜单 DPI（T6）。
- 下一步：T3（剪贴板、撤销/重做），先写 GAP-CRLF-PASTE 的 RED。

## 2026-12-05 · T1（编辑与导航矩阵）

- 改动：
  - 新增 `wg/widgets/textarea_edit_nav_matrix_test.go`（13 个用例函数，全部事件注入、
    无 sleep）：插入位置/选区替换/增补平面/AltGr、D3 Enter 矩阵、Backspace/Delete 边界、
    KeyUp+KeyRepeat、控制字符与 `\r`→`\n`、Ctrl+Tab 契约、导航矩阵、Page 矩阵、
    折叠方向、目标列、Ctrl+词删、OnChanged 契约、边界不变量。
  - 生产修复（先 RED 后修复，均附回归断言）：
    - `FIX-TA-EMPTY-SPAN` textarea.go:796-803：paintLines 窗口缓存跳过条件补
      `hasSpan` 存在性。空行窗口恰为 `{0,0}`，与 winSpan 缺失时的零值相同，
      "编辑后变空的行"会被误判已同步、节点残留旧文本（Enter 文首/空行用例 RED 实证）。
    - `FIX-TA-GOAL-COL` textarea.go:61-63、1107-1116：navKey 目标列记忆（D4）。
      连续 ↑/↓/Page 沿用上次目标 x；当前位置 ≠ 上次纵向落点（点击/编辑/水平导航
      挪过光标）时按当前列重取。GAP-DESIRED-COL 关闭。
    - `FIX-TA-FOLD-VERT` textarea.go:1117-1129：有选区普通 ↑/↓ 折叠——上折起点、
      下折终点，折叠本身不额外跨行。
    - `FIX-TA-ARROW-COLLAPSE` textkeys.go:161-185：有选区普通 ←/→ 只折叠——左折
      `sel.Start`、右折 `sel.End`（旧实现从 `sel.End±1` 走，右移会越过终点）。
      GAP-ARROW-COLLAPSE 关闭。
    - `FIX-TA-CTRL-WORD-DEL` textinput.go:899-934 + textkeys.go:105-119：
      `deleteWordSpan` 按词删除（词边界与 Ctrl+←/→ 同源；有选区只删选区；
      行首/行尾合并相邻换行；一次一条撤销项）。GAP-CTRL-BACKSPACE 关闭。
    - `FIX-TA-CHANGED-GATE` textarea.go:160-176：OnChanged 只对文本变更播报一次；
      纯选区变化（导航/点击/滚轮）只刷新视口不回调。旧实现 lite 钩子不区分
      textChanged，一次 PageDown 就会播报旧值。
- 命令与结果：

  | 范围 | 命令 | 结果 |
  |---|---|---|
  | T1 验收 | `go test ./wg/widgets -run 'TestTextArea(Edit|Nav|Key|Boundary)' -count=1` | **PASS**（6.4s，13 函数） |
  | widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS**（0.96s） |
  | 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | **PASS**（1.84s / 0.12s / 6.55s） |
  | 构建 | `go build ./wg/...` | OK |
  | 格式/静态 | `gofmt -l`（4 个改动文件）、`go vet ./wg/widgets ./wg/input` | 干净 |

- RED→GREEN 证据（修复前 → 修复后）：
  - Enter/文首、Enter/空行：`行 0 节点文本 "aa"，模型 ""`（空行窗口零值跳过重绘）→ GREEN。
  - 折叠：`左折点 4 sel={4 4}，期望 2/空` → GREEN。
  - 目标列：`短→长 行 2 列 4，期望 2/10` → GREEN。
  - Ctrl+退格：`"foo bar ba"，期望 "foo bar "` → GREEN。
  - OnChanged：导航/滚动触发 10 次（全部旧值）→ 0 次；编辑恰 1 次且值完整。
- OPEN-CTRL-TAB 结论：**锁现状**——Ctrl+Tab / Ctrl+Shift+Tab 与 Tab 一致做焦点遍历、
  不插 `\t`（`TestTextAreaKeyCtrlTabContract`）；标签页/文档切换属应用层快捷键，
  控件层不做特判。OPEN 关闭。
- 覆盖矩阵变化：第 2 域 Ctrl+Tab 锁现状；第 3 域升级 5 项（D3 Enter、KeyUp/Repeat、
  OnChanged 导航不触发、不变量、AltGr/emoji 说明）、第 4 域升级 7 项（clamp、词移、
  ↑↓、目标列、折叠、Ctrl+词删、导航不触发 OnChanged）；PageUp/Down 仍 `[~]`
  （caret 可见未断言）。
- GAP/OPEN：关闭 GAP-DESIRED-COL、GAP-ARROW-COLLAPSE、GAP-CTRL-BACKSPACE、
  OPEN-CTRL-TAB；修复中新发现 FIX-TA-EMPTY-SPAN、FIX-TA-CHANGED-GATE（均已闭环）。
  仍开放：GAP-CRLF-PASTE（T3）、GAP-TAB-RENDER（T4）、GAP-RTL-GRAPHEME（T8），
  及其余按原归属。
- 下一步：T2（选区/鼠标/右键菜单），先写 GAP-SHIFT-CLICK / GAP-DRAG-AUTOSCROLL 的 RED。

## 2026-12-05 · T0（基线审计与规格冻结）

- 改动：仅本任务目录（`coverage-matrix.md` 全部项已标状态；本文件）；未改生产代码，
  未触碰工作区其他未提交改动。
- 阅读：`textarea.go` 全文（Build/paintLines/layoutMetrics/onFocus/onWheel/onPointer/
  onKey/navKey/pruneCache）；`input/textinput.go`、`input/textkeys.go`、
  `widgets/textmenu.go`、`widgets/scrollbar.go`；现有 10 个 TextArea 相关测试文件 +
  `wg/input`、`wg/textinput` 测试清单；`examples/textarea/spec.json` 与 `main.go`；
  04 §B11（C28 换行语义）。

### 命令与结果

| 范围 | 命令 | 结果 |
|---|---|---|
| widgets focused | `go test ./wg/widgets -run 'TestTextArea|TestLongLine|TestLargeDoc|TestLongText' -count=1` | **PASS 40/40**（1.04s）；含 ReadOnlyMatrix、LargeText/Position/Function 矩阵 |
| 包级 | `go test ./wg/input ./wg/textinput ./wg/widgets -count=1` | 全 PASS（0.16s / 0.14s / 5.21s） |
| 根包像素 | `go test ./wg -run 'TestTextArea|TestLongLine' -count=1` | **PASS 6/6**（2.43s，blit/ghost/overlay） |

日志：`.shots/textarea-test-coverage/t0-{focused,packages,pixel}.log`（不提交）。

### 审计输出

- 已覆盖：编辑命令/删除合并矩阵、Enter 位置矩阵、导航矩阵（同宽行）、双击/三击、
  深滚动点击映射、水平滚动/窗口化/长行编辑、纵横滚动条策略/量程/滑块几何、
  拖动轨道/翻页/clamp、blit 像素一致与残影、1MB 粘贴与撤销、5 万行深位编辑、
  16 万单行、只读拒绝矩阵、菜单项启用态、Tab 焦点遍历、MaxLength 键入/粘贴、
  IME 组合归属/提交/取消（模型与输入层）。
- 部分覆盖：选区端点/折叠方向、鼠标语义扩展、IME 位置矩阵/候选锚点、
  受控 API/多实例/生命周期、主题/DPI/视觉、右键菜单集成、缓存顶底跳、
  系统剪贴板、性能 p50/p99/内存。
- 缺失：Shift+单击、拖选自动滚动、目标列记忆、焦点/悬停视觉、选区绘制像素、
  组合下划线像素、DPI/主题矩阵、UIA/ATK、真实 IME 手工矩阵、触控/笔、fuzz/soak。
- N/A：软折行、TextArea AutoSize/MaxLines/OnSubmit/密码、多渲染后端。
- OPEN：
  - `OPEN-CTRL-TAB`：Ctrl+Tab 当前按 Tab 走焦点遍历（textkeys.go:186-193 放行
    CodeTab）；成熟应用常为切换文档/标签。T1 锁现状或改契约需拍板。
  - `OPEN-CLICK-COMPOSING`：组合期点击不主动提交组合（onPointer 无 composing
    分支），是否依赖 TSF/IMM 平台裁决需 T4 验证。
  - `OPEN-MENU-RIG`：`controlRig` 无 Overlay，菜单打开/点击/关闭集成测试需扩展
    rig（参考 `widgets/feedback_test.go` 的 `overlayHost`）。

### 决策（冻结）

- **D1 软换行**：不支持；测试只锁定“长行水平滚动 + 窗口化排版”（textarea.go:28-30）。
- **D2 Tab**：焦点遍历、不插 `\t`（已测）；多行粘贴保留 `\t` 在模型，排版/命中契约
  由 T4 实测锁定；若现状为 tofu，记 `GAP-TAB-RENDER` 并按制表位/空格展开修复。
- **D3 Enter**：换行只走字符管线（C28，04 §B11）；Enter/Shift+Enter/Ctrl+Enter
  最终均落 `\n`（Ctrl+Enter 的 WM_CHAR=0x0A），无提交通道；KeyDown 不插文本。
- **D4 目标列**：**实现记忆**。T1 先写 RED（长行第 N 列 → 短行 → 再 ↓ 不漂移），
  再在 `navKey` 记录 desired-x；点击/编辑/水平导航/Home/End/PageUp/PageDown 重置。
- **D5 Value**：**失焦同步**。编辑中以 `Editor()` 为事实源；FocusOut 时
  `Value = editor.Value().Text`；订阅 OnChanged 时仍逐次同步。T7 写契约测试。
- **D6 鼠标**：**Shift+单击扩展 + 拖选视口外自动滚动都实现**。T2 先 RED，再补
  `onPointer` Shift 分支与边缘自动滚动（帧请求驱动），T5 交叉验证滚动几何。
- **D7 无障碍**：本轮**只审计**（T8 产出 `textarea-a11y-platform.md`），不接
  UIA/ATK；无实现证据记 `GAP-A11Y`。
- **D8 RTL/grapheme**：**按 rune 现状**锁定测试并记录 `GAP-RTL-GRAPHEME`；
  字素化单独立项，不在本任务偷改。

### 具体缺口（文件 / 行为 / 预期）

| ID | 位置 | 现状 | 预期 | 归属 |
|---|---|---|---|---|
| GAP-SHIFT-CLICK | textarea.go `onPointer`（961-1015） | 无 Shift 分支，Shift+单击折叠选区 | 从 anchor 扩展到点击点 | T2（D6 实现） |
| GAP-DRAG-AUTOSCROLL | textarea.go `onPointer` | PointerMove 只 ExtendTo，无视口外自动滚动 | 近边缘按帧滚动并扩展选区 | T2/T5（D6 实现） |
| GAP-DESIRED-COL | textarea.go `navKey`（1060-1117） | 每次由当前列 `colX` 重算 | 记忆目标 x，跨短行不漂移 | T1（D4 实现） |
| GAP-ARROW-COLLAPSE | textkeys.go `move`（155-168）+ textinput.go `MoveCursor`（572-581） | 有选区按 ← 落 `sel.End-1` | 左/上折起点，右/下折终点 | T1 |
| GAP-CTRL-BACKSPACE | textkeys.go `isEditingKey`（186-193） | Ctrl+Backspace/Delete 只删 1 rune | 按词删除 | T1 |
| GAP-WHEEL-HIPREC | textarea.go `onWheel`（944-951） | delta < 半行时强制 ±3 行 | 精确 delta 累积/平滑，不跳变 | T5 |
| GAP-CRLF-PASTE | textinput.go `filter`（834-855） | `\r\n` 各写一个 `\n` → 双换行 | CRLF 归一为单个 `\n` | T3 |
| GAP-VALUE-SYNC | textarea.go `onLiteEdited`（157-163） | 未订阅 OnChanged 时 Value 滞后 | 失焦同步（D5） | T7 |
| GAP-FOCUS-STATE | textarea.go Build（200-210） | 只有静态边框/底色，无 hover/focus 态 | 对齐 antd active（Input `statusBorder`+光晕） | T6/T7 |
| GAP-TAB-RENDER | wg/text 无 tab 处理 | 粘贴 `\t` 渲染未知（疑 tofu） | 制表位/空格展开，测量/命中一致 | T4 |
| GAP-CACHE-JUMP | textarea.go `pruneCache`（331-349） | 只裁 scrollLine 上方远行 | 顶底反复跳后缓存有界（≤700） | T5 |
| GAP-A11Y | 全仓无 UIA/IAccessible/ATK | 屏幕阅读器不可见 | T8 审计 + 后续立项 | T8 |
| GAP-REAL-IME | 单测仅 fake session | 真实 IMM/TSF 矩阵缺失 | T8 手工清单 + 证据 | T8 |
| GAP-MENU-TESTS | textmenu.go | 打开/点击/关闭无控件级测试 | overlay rig + 4 项启用态 + 只执行一次 | T2/T7 |
| GAP-RTL-GRAPHEME | rune 计数/导航 | emoji ZWJ/组合符未定义 | 现状锁定 + 单独立项（D8） | T1/T8 |
| GAP-TOUCH-PEN | 无 | 触摸/笔选择/滚动未覆盖 | T8 审计 | T8 |

### 覆盖矩阵变化

- `coverage-matrix.md` 全部 17 域逐项状态已填：`[x]`/`[~]`/`[ ]`/`[N/A]`，无空白项。

- 下一步：**T1**（编辑与导航矩阵）。新增 `wg/widgets/textarea_edit_nav_matrix_test.go`；
  生产修复仅 D4 + GAP-ARROW-COLLAPSE + GAP-CTRL-BACKSPACE，先 RED 后修复；
  OPEN-CTRL-TAB 在 T1 开工时给结论。

## 2026-12-05 · 立项与交接包

- 创建任务 `textarea-test-coverage`（state=NEW，component=TextArea）。
- 产出：
  - `plan.md`：上下文、规格边界、T0–T10 任务、验收、命令、启动提示词。
  - `coverage-matrix.md`：按 17 个域组织的逐项覆盖矩阵（T0 已完成填状态）。
  - `progress.md`：本文件。
- 任务来源：上一轮对话中整理的“自绘多行 TextArea 全功能测试覆盖”清单。
- 当前未执行任何生产代码改动。

### 交接包定稿

- 校正了计划中的实际测试路径：`wg/textarea_longline_test.go`、
  `wg/textarea_scroll_test.go` 在 `wg/` 根目录，不在 `wg/widgets/`。
- T8 产出文件名统一为 `wg/tasks/textarea-test-coverage/textarea-a11y-platform.md`。
- 现有测试补充了 `wg/textinput/*test.go`。
- 文档入口固定为：`plan.md` → `coverage-matrix.md` → `progress.md`；三者均在本目录。

### 当前工作区注意

工作区已有未提交/未跟踪改动（不要覆盖、不要回滚）：

- `wg/examples/internal/audit/spec.go`
- `wg/examples/textarea/spec.json`
- `wg/input/textinput.go`
- `wg/tasks/ledger.json`（本任务创建时更新）
- `wg/textarea_longline_test.go`
- `wg/widgets/scrollbar.go`
- `wg/widgets/textarea.go`
- 未跟踪：`wg/widgets/textarea_function_matrix_test.go`、
  `wg/widgets/textarea_large_text_test.go`、`wg/widgets/textarea_longline_edit_test.go`、
  `wg/widgets/textarea_position_matrix_test.go`
- 本任务目录：`wg/tasks/textarea-test-coverage/`

执行 Tn 前先 `git status --short`，确认没有把用户正在改的文件当成自己的改动。

## 模板：下一轮追加

```markdown
## YYYY-MM-DD · Tn

- 改动：
- 新增测试：
- 命令与结果：
- 覆盖矩阵变化：
- GAP/OPEN：
- 下一步：
```
