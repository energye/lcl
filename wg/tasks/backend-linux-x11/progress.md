# backend-linux-x11 · 进度

## 1. 实施记录

### T0 环境打通（2026-12-16，已完成）

- 交互通道：VMware Workstation 16 `vmrun`（D 盘安装）+ Ubuntu 22.04.3
  （F:/VMware）；客机账号 yanghy（sudo）；**Git-Bash 下必须
  `MSYS_NO_PATHCONV=1`**，否则 `/tmp/...`、`/usr/bin/env` 会被改写为
  Windows 路径（首轮 runProgramInGuest 误报"未找到文件"的根因）。
- vmrun 客机操作（listProcesses/createTempFile/copyFile/runScript）验证通过；
  `C:/Program Files (x86)/VMware` 仅是 VIX 库，Workstation 主程序在 D 盘。
- Xvfb：apt 首轮因 `cdrom://` 源无 Release 失败 → 已禁用该源并安装
  `xvfb x11-utils`；`Xvfb :99 -screen 0 1280x1024x24` 已在跑，
  xdpyinfo 确认 X.Org 1.21.1.4；验收脚本固定 `-dpi 96`（S=1）。
- 扩展：MIT-SHM / SHAPE / XFIXES / XTEST 全部存在（SHM 呈现 + XTEST 注入可行）。
- 字体/字形：CJK=Noto Serif CJK SC（另有 AR PL UMing）；libfreetype 6.18.1
  存在（purego 字形后端可行）。

### T1 X11 wire（已完成，2026-12-16）

- `wg/platform/x11/wire.go`：连接（/tmp/.X11-unix/X<n>，TCP 兜底）、
  setup 握手解析（screen/visual/pixmap-format/resource-id-base，TrueColor 24）、
  NewXID 资源分配、InternAtom 缓存、请求/回复/事件编解码、MIT-SHM
  （QueryVersion/Attach/Detach/ShmPutImage）、GetKeyboardMapping、
  cursorfont 光标、GetImage（验收取回像素）、WaitReadable（select）。
- **验收**：`WG_X11_INTEGRATION=1` 集成测试在
  - Xvfb `:99`（1280×1024）：PASS；
  - 桌面 `:1`（Xwayland 1918×958，`WG_X11_HOLD_MS=4000` 可视化停留）：PASS；
  两处均"建窗→Map→Expose→MIT-SHM 全帧上屏→GetImage 逐像素一致
  （320×200）→PNG 落盘"。
- **协议铁律（python 探针矩阵实证，全部写进 08 手册）**：
  ①核心回复首字节=1（无 0x80 标记；否则回复被当事件吞→超时）；
  ②GetKeyboardMapping：byte4=first-keycode、byte5..7=count（非对齐 CARD16）；
  ③ShmAttach=4 words：shmseg(XID 客户端分配)+shmid(SysV)+readOnly；
  ShmPutImage=10 words 引用 XID；④XID 必须从 setup resource-id-base 分配
  （硬编码在 Xwayland 撞车→BadIDChoice）；⑤无 backing store 时 Map 前绘制
  被丢弃——壳语义=映射/暴露后再提交；⑥事件等待 select 等可读再整包读；
  ⑦请求 body 长度逐字段核算；⑧编译链禁管道掩退出码，拷入/运行前 md5 双验。

### T2 壳（实施中，2026-12-16）

- 已落地：`platform/x11`（App/Window/Binder/SHM Presenter/事件循环 select{X,pipe}、
  keysym→语义键码+RawChar 文本、XGrabPointer 捕获、cursorfont 光标、
  WM_DELETE_WINDOW、PixelProbe=GetImage 经 InvokeSync 回 UI 线程）；
  `platform/linux` 服务；`platform/freetype`（purego dlopen，灰度 AA，
  **FT_BBox=4×8 字节布局坑已修**）；`platform/default` Linux→x11；
  launcher `--host=x11`/Linux 缺省 x11。
- 编译门禁：GOOS=linux 与 Windows 全树 `go build ./wg/...` 均通过；checkdeps OK。
- **首跑冒烟（button --shot --host=x11 on Xvfb :99）暴露**：
  ① freetype Warmup SIGSEGV → FT_BBox 布局错误（已修）；② CreateGlyphCursor
  长度 32→28（已修）；③ 当前：frames=1 但 **painted=0**（首帧 composite 判
  未提交/未走 Present）+ **退出 InvokeSync/Quit 链挂住 EXIT=124**——
  下一步：查首帧 presented 语义（X 壳 renderFrame 的 Present 条件）与
  UI 循环 drainInvoke/Quit 唤醒路径。

### T2 冒烟定位（2026-12-16 末轮，持续）

已修复：InternAtom only_if_exists 语义位（false→1 写反→原子=0→ChangeProperty
BadAtom+WM_DELETE 原子查询 10s 超时）；shell trace 缺 os import 导致的
"旧二进制假复现"（编译失败未察觉——再次印证编译链必须核对 md5/日志）。

当前卡点（b5.log 证据）：事件循环消费 MapNotify(19)/Expose(12)/Enter(7)
后**不再回到 select**（"event 7 end" 后无任何 shell trace），随后帧线程
250ms 回退 inline 出了 frames=1（suppress=false），pipe 唤醒(wake)从未被
观察到 → shot 拿 painted=0，InvokeSync/Quit 随之挂住（EXIT=124）。

下一步（按此顺序）：
1. 在 wake()、selectTwo 入口、drain 循坏每个 WaitReadable 分支加 trace，
   确定 UI 线程停在哪一次调用（嫌疑：drain 中 ReadEvent 阻塞——evq 里
   是否有截断/半包？）。
2. 怀疑点：Expose 处理 onExpose→sink.RequestFrame 正常；Enter(7) 分发后
   WaitReadable(0)+ReadEvent 遇 evq 残留事件循环；若 ReadEvent 在
   WaitReadable 未真正可读时被调用会阻塞（select 可读≠完整32字节）。
3. 修复方向：ReadEvent 前始终以 select 判 fd（不用 evq 短路）；drain
   改为"可读才读一包"；renderOnMain 的 250ms inline 回退在交互壳应改为
   继续等待（或 walk 循环），保证帧只在 UI 线程合成。
4. 修通后重跑 `button --shot --host=x11`（:99 与 :1 双显示）→ 文档页/
   暗色审计 → T3/T4 → 探针/台账/Windows 全量门禁 → close。

### T2 卡点根因定位（2026-12-16 末轮，b5.log 字节级证据）

**根因（协议层，四处级联）**：

1. **异步错误事件被 roundTrip 误判为本请求失败**：b5.log 第 40 行，
   `CreateGlyphCursor(153,154)` 产生的 BadValue 错误事件（seq=11，属更早
   的 no-reply 请求）在 `InternAtom(seq=22)` 的 roundTrip 等待中被读到，
   代码 `case code==0: return err` 立即返回——**seq=22 的回复滞留流中**。
   X11 语义：错误按请求序到达，seq 与在途请求不符即异步错误，不得影响
   当前请求（Xlib 同语义：错误进 handler，请求照常）。
2. **连锁错位**：`installWMProtocols` 两个 InternAtom 是**先行求值**，
   seq=23（WM_DELETE_WINDOW）照常发出；其 roundTrip 读到 seq=22 的滞留
   回复 → 序号不匹配 ErrBadReply 返回 → **seq=23 的回复也滞留**；
   WM_DELETE_WINDOW 属性未设置成功。
3. **ReadEvent 吞回复后继续阻塞读**：事件循环消费完 evq 里的
   MapNotify(19)/Expose(12)/Enter(7) 后，读到滞留的 seq=23 回复
   （code==1）→ "无请求在途却收到回复：吞掉（防御）"分支 → 再
   `io.ReadFull` 等下一个 32 字节——服务器再无输出 → **永久阻塞**。
   这正是"event 7 end 后无任何 trace、wake 从未被观察"的死锁点。
4. **250ms inline 回退把死锁伪装成 frames=1/painted=0**：UI 线程死锁
   期间帧线程按回退内联合成（suppress=false），与"帧只在 UI 线程合成"
   的 P0 设计相悖；shot 的 PresentStats/InvokeSync 全部挂住（EXIT=124）。

**修复（本轮已落码）**：
- `wire.go roundTrip`：错误事件 seq≠在途 seq → 记录 asyncErr（diagnostic
  AsyncError()）并继续等本请求回复；
- `wire.go ReadEvent`：**恰好消费一个协议包**，回复返回 ErrStrayReply
  （不再循环阻塞等下一包）；事件循环对 ErrStrayReply 继续下一拍；
- `binder_linux.go initCursors`：cursorfont 共 154 字形，X_cursor(153)
  的 mask 字形（154）越界 BadValue——mask=None 实心字形（与 Xlib 行为
  一致），错误源同步消除；
- `container.go renderOnMain`：投递成功后**禁止帧线程内联合成**——交互
  壳的帧只允许 UI 线程合成；消息循环未启动/唤醒丢失时每 250ms 重投等
  待；调度器已停（窗口关闭）才放弃；
- `shell_linux.go selectTwo`：支持无限阻塞（-1）：跨线程动作全部经唤醒
  管道先行，静止窗不再 16ms 轮询空转；
- `wire.go parseEvent` 三处布局勘误（按 X11 规范核对）：
  ConfigureNotify 尺寸在 b[20]/b[22]（原误读 x/y）；ClientMessage
  format=b[1]、data 起 b[12]（原整体偏移 4 → WM_DELETE 判永不成立）；
  SelectionRequest owner/requestor/selection/target/property 各归正确偏移。

**新增（T3/T4 预备，已编译验证）**：
- `platform/x11/xtest.go`：QueryExtension(XTEST)+FakeInput（Move/Button/
  Wheel/Key，keysym→键码用本连接映射表）；
- `platform/x11/clipboard.go`：CLIPBOARD/UTF8_STRING 选择权 + 外部
  SelectionRequest 供给 + 读路径 ConvertSelection 短泵（300ms 上限，
  非 SelectionNotify 事件顺序补回 evq）；接入 Window.Services 与
  handleEvent 路由（SelectionRequest/Clear）；
- `wg/cmd/wg-xtest`：XTEST 注入 CLI（-move/-click/-wheel/-key/-type 按
  出现顺序执行；Linux 验收工具入口）。

### T2 冒烟通过 + 文字链路三连根因（2026-12-16 深夜轮）

**T2 修复闭环后的 VM 实测（:99 与 :1）**：
- 事件循环回 select 正常（trace 持续 select/wake），Map/Expose/Enter
  全派发，shot painted≥2、EXIT=0；两显示 PNG 逐字节一致
  （md5 91f7817d…，800×600）。卡点从"死锁"转为验收通过。

**冒烟暴露的三层文字缺陷（均为通用根因，跨平台修复）**：
1. **layout-only 字体加载漏 CFF**（third_party font.go wg 补丁）：
   NewFontForLayout 只给 glyf 行走 ParseGlyfBounds 快路径，CFF 字体
   （Linux Noto CJK 全是 CFF）直接不加载 → GlyphExtents 全 false →
   harfbuzz shaping 把整个字形（含 advance）清零 → 整页无字、按钮
   塌缩到最小宽（spec 审计 9 条 geometry/template 失败实证，宽度
   32 vs 期望 58-64）。修复：CFF/CFF2 结构解析移出 outlines 门槛
   （charstring 仍按字形懒解释并缓存）；Windows TrueType 行为不变。
2. **FT_Vector/FT_Matrix 的 FT_Pos/FT_Fixed 是 C long（amd64 8 字节）**：
   freetype Provider 用 int32 镜像 → delta.y 读栈垃圾 → 巨量平移 →
   FT_Err_Raster_Overflow(0x62)，所有字形掩版取不到（charstring 直调
   LoadGlyph 成功、经 SetTransform 后必失败的最小矩阵实证）。
   修复：ftMatrix/ftVector 全 int64（FT_BBox 同坑的第二例）。
3. **平台字体输入下发晚于首次 Build**（container.go）：MountWidget 会
   立即 Build（布局引用解析器 face），而 UIFamily 到 Start 的 binder
   才下发（Linux SystemUIFont≠默认族名触发引擎丢弃解析器）→ 场景里
   烘焙的 Layout 全部指向旧 face，FaceLocation 失配 → 掩版整页取不到
   （Windows 族名恰等于默认值从未暴露）。修复：NewContainer 在任何
   排版前用 win.Services().SystemUIFont()+Scale 下发输入，binder 后续
   同值调用自然 no-op。

**呈现/输入链路新发现与修复**：
- **ShmPutImage 语义**（滚动后画面撕行/崩溃实证）：source totalW/H
  必须是**段内整图**尺寸（服务器按它算行宽+校验段容量），子区只走
  srcX/srcY；offset 必须为 0（曾传脏区起点 → offset+totalH*行宽越段尾
  → BadValue 且错误被当致命杀窗口）。修 wire/presenter/集成测试。
- **ButtonPress 按钮号在 detail(b[1])**，曾误读 b[30]（same-screen 恒
  1）——滚轮 4/5 全被当左键（点击能"凑巧"工作）。修复后滚轮链路
  dispatch path=[scroll-both…] 消费，滚动画面干净。
- 事件循环 **evq 积压**：roundTrip 期间排队的事件在 fd 不再可读时永不
  派发（全日志 0 条 event trace 实证）→ 循环顶先 drainEvents。
- 事件循环**异步 X 错误不再致命**（Xlib 同语义：记录+继续）；此前一次
  坏帧能把整个窗口杀掉。
- **XTEST 协议字节**（头文件 xtestproto.h 为准）：FakeInput minor=2、
  请求体 32 字节（含 pad4/deviceid；28 字节=BadLength）；注入前用
  QueryPointer 自证（640,512→245,43→400,300）。

**T4 输入链路验收（XTEST 真实注入 + 窗口像素回读，:99）**：
- `wg-xtest` 扩展：-find（_NET_WM_NAME 递归找窗）、-capture（GetImage
  →PNG）、-query（QueryPointer）、-close（SendWMDelete 走关窗协议）。
- hover：Primary 悬停变色（md5 833523…，移开还原 812fed…）；
- click：浅/深主题整体切换（91f781→638fff/812fed 大面积像素差）;
- wheel：-4 档滚到演示区（干净渲染，滚动前/后 PNG 不同）；
- drag：滚动条滑块拖动滚动（按下→Motion→Release 全链路）；
- key：input 页点输入框聚焦（caret/蓝框）→ 键入 wg123 → "当前内容:
  wg123" 实时回显 → BackSpace 删除 → 四阶段 PNG md5 全不同；
- 文档页审计（spec 口径）：button 浅色 failed=0、暗色 failed=0；
  input failed=0；app failed=0（均为 EXIT=0）。
- 定位插曲：目测截图坐标偏 40px 导致 click 落空——用 WG_HIT_DUMP
  场景 bounds dump 校正（node input {{72 487} {492 519}}），非缺陷。

### T3 剪贴板与协议勘误（2026-12-17 收尾轮）

**剪贴板两次失败→两个协议级根因（均以系统头文件为准修正）**：
1. **SendEvent 布局**（BadLength）：propagate 就在请求头 data 字节，
   destination@4、event-mask@8、event@12，sz_xSendEventReq=44——按
   "destination4+propagate+pad3" 自造 48 字节必 BadLength；此前外部
   应用来取剪贴板（SelectionRequest→SendEvent 回执）全部失败，xclip
   读回超时。
2. **ConvertSelection opcode=24**（23 是 GetSelectionOwner）：粘贴
   方向（外部→本应用）曾把 GetSelectionOwner 当转换请求发出——异步
   BadAtom 被吞、SelectionNotify 永不到达（短泵 300ms 超时实证）。
   修正后双向通过：
   - 复制：Ctrl+A/C → `xclip -o -selection clipboard` = "wg123"；
   - 粘贴：xclip 设 "hello-clip" → Ctrl+V → 输入框与"当前内容"实时
     回显 hello-clip（PNG 证据），Ctrl+A/C 回读 = "hello-clip"。
3. **WM_DELETE 关窗**：wg-xtest -close（ICCCM 客户端消息）→ 应用
   干净退出（pgrep 无残留）。

### T6 收口（2026-12-17）

- 探针 `linux-x11-shell`：covers platform/**、container、text、
  third_party font、textdraw、input、launcher；命令=Windows 侧
  GOOS=linux 交叉编译平台子树（x11/linux/freetype/default/wg-xtest）
  + 字体输入时序不变量（NewContainer 先下发 SystemUIFont，binder
  阶段同值重发无操作，场景 glyph FaceLocation 全可定位）。
- 最终二进制（md5）：button a64d2ad9…、app 4e615d32…、input
  7774d2f2…、x11.test fa9b4a00…、wg-xtest e349037a…（宿主/客机双验）。
- 最终验收矩阵（收拾后二进制，全部 EXIT=0）：x11 wire 集成 PASS
  （ShmPutImage→GetImage 逐像素一致）；button --shot :99/:1 双显示
  **PNG 逐字节一致 91f7817d…**（非白 6968/7500、非背景 27728）；
  spec 审计 button 浅色/暗色/input/app failed=0；交互链与剪贴板见
  §T4/T3；关闭协议干净退出。
- **全量门禁 PASS tree=ef2cede3** audits=110/110（含 auditsDark 15/15，
  Windows 缺省 win32 壳口径不变）+ 158 步全 PASS（build/vet/checkdeps/
  test/diag 矩阵/全 probes 含 linux-x11-shell）；任务 verify
  tree=43ab6472。
- 停点已到：等待用户真窗复验（:1 桌面 Xwayland + 真实键鼠）与
  提交授权；未授权不提交、不 push。
