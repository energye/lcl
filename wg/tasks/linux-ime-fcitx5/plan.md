# linux-ime-fcitx5 · 计划（双后端功能对齐轮）

> 状态：IMPLEMENTED（T0–T5 完成并 VM 实证；待探针/门禁/close，2026-12-17）。归属 ime-platform-service R4 续。
> 目标：**IBus 与 Fcitx5 两套客户端功能做齐做全**，对标成熟 embedder
> （Qt fcitx5 platforminputcontext、fcitx5 dbusfrontend 规范、
> Chromium/GTK 的 IBus 语义），不是"能弹出组合串"的最小实现。

## 1. 功能矩阵（对标成熟框架）

| # | 能力面 | 成熟框架语义 | IBus 现状 | 本轮目标 |
|---|---|---|---|---|
| 1 | 会话生命周期 | CreateIC→Capabilities→Focus→Engine；密码不接引擎 | ✅ 已交付 | 保持 |
| 2 | IME 先行按键 | ProcessKeyEvent 同步裁决；**ForwardKey 回传** | 部分（未处理 ForwardKeyEvent） | 补齐 |
| 3 | 内联组合 | preedit 文本+**游标**+**分段属性**（下划线/强调） | 部分（无游标/属性，整段下划线） | 补齐 |
| 4 | 周边文本 | SetSurroundingText + DeleteSurroundingText（上下文候选/整句） | ❌（契约提供者未接线） | 接线 |
| 5 | 候选导航 | 光标矩形上报；翻页/点选 API；AuxText/LookupTable | 部分（仅定位；LookupTable 丢弃） | 补齐 |
| 6 | 引擎/分组 | 列表查询+切换+全局信号（IBus GetEngines/SetGlobalEngine/GlobalEngineChanged；fcitx AvailableIM/SetCurrentIM/CurrentIM/Groups） | 部分（仅首次 SetEngine） | 补齐 |
| 7 | 输入属性 | 中英/半角等属性菜单与激活（IBus Properties/PropertyActivate；fcitx 等价面） | 部分（只做一次 InputMode 切换） | 补齐 |
| 8 | 热启用 | daemon 重启/崩溃 → 自动重建并回放状态；引擎切换热感知 | ❌ IBus 无断线重建 | 两后端实现 |
| 9 | 自动选择 | XMODIFIERS→活探测→WG_IME 覆盖 | ❌ 只接 IBus | 实现 |
| 10 | 双壳 | x11/wayland 共用、会话隔离、关窗清理 | ✅ | 保持并扩展 |

面板边界（文档化）：候选 UI 沿用**服务端面板**（与 GTK/Chromium-IBus 同路径），
客户端自绘面板不做；Wayland 无屏幕原点 → 候选绝对定位标注缺口。

## 2. 协议事实（fcitx5 5.0.14 源码实证）

- 服务 `org.fcitx.Fcitx5`；入口 `/org/freedesktop/portal/inputmethod`
  接口 `org.fcitx.Fcitx.InputMethod1`：
  `CreateInputContext(a(ss)) → (o path, ay uuid)`（program/display 键值对）；
- IC `/org/freedesktop/portal/inputcontext/<N>` 接口
  `org.fcitx.Fcitx.InputContext1`：
  FocusIn/FocusOut/Reset/SetCursorRect(iiii)/SetCursorRectV2(iiiid)/
  SetCapability(t)/SetSupportedCapability(t)/SetSurroundingText(suu)/
  SetSurroundingTextPosition(uu)/DestroyIC/PrevPage/NextPage/
  SelectCandidate(i)/InvokeAction(ui)/**ProcessKeyEvent(u,u,u,b,u)→b**；
- 信号：CommitString(s)、**UpdateFormattedPreedit(a(si)i)**、CurrentIM(sss)、
  **ForwardKey(uub)**、DeleteSurroundingText(iu)、UpdateClientSideUI(…a(ss)iibb)；
- state 修饰位与 X11 掩码同值；IC 生命周期绑定调用方连接（断开即销毁）。

## 3. 里程碑

- **T0 oracle 双框架**：fcitx5 用 gdbus 建 IC + XTEST 键入，实证
  preedit/Commit/ForwardKey/CurrentIM/引擎切换/daemon 重启时序；IBus 侧
  补录 ForwardKeyEvent/属性/周边文本 oracle。
- **T1 共享 D-Bus 包**：`platform/linux/dbus`（自 ibus/dbus.go 抽取：会话/
  私有总线、addMatch+arg0、变体递归解码、NameOwnerChanged）；
  ibus/fcitx 双包复用。
- **T2 fcitx5 后端**：Method/Binding/KeyFilter/CompositionState/
  NameOwnerChanged 看护；格式化 preedit 解码（分段+游标）；ForwardKey；
  DeleteSurroundingText；CurrentIM；可用引擎列表。
- **T3 契约升级**（同轮同步 contracts/assert_m*/diag/docs）：
  - `CompositionStyle` 分段子句 + preedit 游标 → widgets 编辑器分段渲染；
  - `SurroundingTextProvider` 首次接线（焦点/编辑节流上报 + 删除应用）；
  - 可选 `EngineController`/`PropertyController`（列表/切换/属性/激活）
    经 Service 透传、容器可达；ForwardKey 回传语义（被转发键走引擎键链
    且不重复）。
- **T4 IBus 补齐**：UpdatePreeditText cursor_pos + IBusAttrList 属性映射；
  ForwardKeyEvent；SupplementaryText 接线（SetSurroundingText +
  DeleteSurroundingText 信号）；GetEngines/SetGlobalEngine/
  GlobalEngineChanged；Properties 跟踪与激活；CandidateClicked/
  PageUp/Down 等导航 API；**断线热重建**（连接失效→重读地址→重建会话，
  下一次按键/焦点惰性恢复）。
- **T5 选择策略**：`XMODIFIERS`（@im=fcitx|ibus）→活探测（Fcitx5 owner /
  IBus 地址文件）→`WG_IME=ibus|fcitx|auto|none`；两框架并存 A/B。
- **T6 双壳×双后端验收（VM）**：
  - 逐键 preedit（游标/分段可见）+ 空格 CommitText `你好`；
  - 引擎切换 pinyin↔keyboard-us 行为正确（含热感知）；
  - kill daemon → 重启 → 不重启应用继续输入（两框架各自证据）；
  - 周边文本：长句候选区别于无上下文（数值/截图）；
  - XMODIFIERS/ WG_IME 选择 A/B；键盘链路计时。
- **T7 台账/探针/门禁/close**：05（契约/依赖表）、08 §10 扩 fcitx5 配方、
  coverage-audit、ime-platform-service R4 更新；探针（双后端 KeyRouting/
  编译/契约断言）；verify→全量门禁→close→停（真窗复验+提交授权）。

## 4. 验收口径

- 两后端行为同表：#1–#10 全部有真机证据；harness 对比 IBus/Fcitx5 在
  相同按键序列下的 preedit/commit 序列一致（引擎差异除外）；
- daemon 重启后首键即恢复组合；组合期断连不产生脏串/卡键；
- 交叉编译四目标绿；全量门禁 110+15+§6A 不缩减。

## 5. 非目标

- fcitx4(org.fcitx.Fcitx)/搜狗老生态；客户端自绘候选面板；
  Wayland text-input-v3（R5）；Wayland 候选绝对定位。
