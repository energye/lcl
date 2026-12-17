# linux-ime-ibus · 进度

## 1. T0 oracle（VM，python 持久连接探针）

- 会话总线有 ibus 名但**无对象**：对象全在私有总线 →
  `~/.config/ibus/bus/yanghy-<machine>-unix-<display>` 文件里 `IBUS_ADDRESS=`；
- InputContext 随**创建它的连接**析构（每次按键新开连接→context 失效）；
- 报错链实证（顺序铁律）：
  1. 不 `SetCapabilities` 直接 `FocusIn` → "does not support focus"；
     FOCUS=1<<3，验收用 63（PREEDIT/AUX/LOOKUP/FOCUS/PROPERTY/SURROUNDING）；
  2. 无焦点 `SetEngine` → "Context which does not has focus can not change engine"；
  3. 全新 daemon 引擎=simple：必须 `SetEngine("libpinyin")`；
  4. libpinyin 初始**英文直通**（ProcessKeyEvent consumed=false）：一次
     `PropertyActivate("InputMode",0)` 后才 consumed=true；
- 信号时序：UpdatePreeditText/CommitText/HidePreeditText 出现在方法回复
  前后（同一写批次），每次裁决后同步排空即可逐键驱动 Client；
- 判据 oracle：nihao 逐键 preedit `年→你→你和→你哈→你好`，空格
  CommitText `你好`。

## 2. T1 契约（wg/textinput/key.go）

- `KeyInput{KeyVal,KeyCode,State,Down}`（X11 keysym / IBus keyval 同编码；
  修饰位=IBusModifierType：1 Shift/4 Control/8 Mod1/64 Mod4，release=1<<30）；
- `KeyFilter` 可选接口 + `Service.FilterKey` 委派（未实现后端恒放行）；
- `HostScreen`（候选定位屏幕原点；可选）。
- 探针 `TestProbeLinuxIMEKeyRouting` 覆盖委派/放行语义（门禁内执行）。

## 3. T2 后端实现

| 文件 | 内容 |
|---|---|
| `platform/linux/ibus/dbus.go` | purego dlopen libdbus-1：私有连接/注册/addMatch/同步调用/回复与信号参数解码（含变体递归）；Iterator 类型码 `'r'/'e'`；DBusMessageIter 72 字节→存储 128 |
| `platform/linux/ibus/method.go` | Method（Start/Prewarm/Attach/Stop）+ Binding（Focus/Blur/SetCaret）+ KeyFilter（ProcessKeyEvent→consumed，随后 drain 信号驱动 Client 组合/提交）+ CompositionState；密码不接引擎；`WG_IBUS_ENGINE`/`WG_IBUS_TRACE`/`WG_NO_IBUS` |
| `platform/linux/ibus/stub_other.go` | 非 linux 占位（交叉编译） |
| `platform/linux/textinput_linux.go` | 线程级服务池（textinput.Pool）+ 窗口级会话 + 每窗宿主回调（Scale/Frame/Origin）——与 Windows 同构；最后窗口关闭才停服务 |
| `platform/linux/linux.go` | Services.TextInput() → ibus 单例（WG_NO_IBUS 禁用；惰性） |
| `platform/x11/{binder_linux,shell_linux,wire}.go` | 键路由（keySym+ibusState）+ TranslateCoordinates/WindowOrigin（候选定位）+ 关窗清理 |
| `platform/wayland/{binder_linux,shell_linux}.go` | 键路由（xkb KeySym + 修饰位）+ surface id 作会话身份 + 关窗清理 |

## 4. T3 验收记录（2026-12-17，VM）

### 4.1 开发期三个根因修复（本机实证）

1. `CreateInputContext` 回复对象路径类型 `'o'` 未解码 → "未返回路径"（补 typeObjPath）；
2. IBusText 参数是结构体：`dbus_message_iter_get_arg_type` 结构码=`'r'`、
   字典条目=`'e'`（原用 `'('`/`'{'` 永不命中 → 文串全 nil）；
3. `DBusMessageIter` x86-64 实际 72 字节，原按 64 字节存储 → 深层信号解析
   栈溢出 SIGSEGV（`purego.RegisterFunc` cgcall）；扩到 128 字节。

### 4.2 X11（Xvfb :99，XTEST 键入；`--width=800 --height=600`）

```
ibus: engine=libpinyin 已激活
ibus: focus win=4194304 typ=0
ibus: key kv=6e kc=57 down=true -> consumed=true
ibus: preedit "年" … preedit "你" … preedit "你和" … preedit "你哈" … preedit "你好"
ibus: signal CommitText args=[[IBusText … 你好 …]]      （空格）
```
截图：`j3-typing.png`（preedit 你好）md5=1c28c989…，`j3-commit.png`
（提交后）md5=d712223a…（两帧不同；字段=你好，"当前内容：你好"）。

### 4.3 Wayland（sway headless + wlroots 虚拟键盘，grim 整屏）

同一 trace（年→你→你和→你哈→你好 → CommitText 你好）；`k-typing.png`
md5=b40abc65…、`k-commit.png` md5=4bed1aaa…；grim 整屏字段=你好。

### 4.4 A/B（WG_NO_IBUS=1，X11）

无任何 `ibus:` 日志；原始键入落 `nihao`（j4-ab.png md5=c9f31bdf…）——
证明消费链路来自 IBus 后端而非键链其他环节。

### 4.5 Pool 重构回归（线程级服务+窗口级会话）

重跑三组：X11 trace 6 行 preedit/commit、md5 与 4.2 逐位相同；
Wayland md5 与 4.3 逐位相同；A/B 同上。

### 4.6 探针

`go test -tags gateprobe ./wg/internal/gate/probes -run ^TestProbe(LinuxIMEKeyRouting|LinuxIMEBuild)$`
= ok（含 linux 全子树交叉编译）。

### 4.7 按键链路计时（§6A 口径，FilterKey 同步往返+drain 实测）

| 场景 | 首键（含 libpinyin 激活/词库冷载） | 稳态按键（press 往返+信号排空） |
|---|---|---|
| X11 :99（XTEST） | 145.6ms | 2.1/25.3/10.6/32.7/2.4/31.7/14.8/35.1/44.7/7.5ms（n i h a o 与空格；多数 2–35ms） |
| Wayland sway（虚拟键盘） | 67.5ms | 1.8/11.5/0.9/21.5/1.0/10.8/1.1/11.5/1.1/3.3ms（与 X11 同量级，局部更优） |

首键成本=引擎激活（一次，若前台预激活可前移；点击聚焦已触发）；稳态为
同步 D-Bus 本地往返+信号解析，无跨线程投递。截图 md5 与 4.2/4.3 逐位一致
（计时改动不影响渲染）。

## 5. 待办（T4）

- [x] 任务卡/探针
- [ ] 05/08/coverage-audit 台账（本轮已改，待复核）
- [ ] Windows 全量构建/vet/checkdeps/test
- [ ] wg-gate task verify → 全量门禁 → close
- [ ] 停点：用户真窗复验 + 提交授权（未授权不提交不 push）
