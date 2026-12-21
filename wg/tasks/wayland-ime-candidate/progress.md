# wayland-ime-candidate · 进度（2026-12-18）

## 状态

- SPEC_RED：用户反馈已导入。
- 实现：
  - IBus Wayland 路径改调 `SetCursorLocationRelative`（VM 内
    IBus 1.5.26 源码确认；GTK `ibusimcontext.c` Wayland 分支同款），
    坐标 = 客户区物理像素 + CSD 标题条偏移。
  - caret 移到 `binding`（每窗独立）：`pushCaretFor` 仅聚焦窗生效；
    Focus/重连回放该窗 caret。
  - fcitx Wayland `SetCursorRect` 计入 CSD 偏移。
  - **fcitx ClientSideInputPanel**：Wayland 下声明客户端候选面板
    （cap 1<<39），解析 `UpdateClientSideUI`（preedit/auxUp/auxDown/
    label+text/selected/layoutHint/hasPrev/hasNext），在 Wayland
    presenter 按 **fcitx classicui 默认主题**渲染：
    - 默认横向列表（`Vertical Candidate List=false`，NotSet 也走横向；
      layoutHint=Vertical 时竖排、满宽高亮）；
    - 白底 2px `#c0c0c0` 边框、文字黑，选中/悬停底 `#808080` 白字
      （hover 优先于选中）；
    - 文字边距 5/内容边距 2，右下 prev/next 箭头（无可用变暗、面板内
      垂直居中），高亮框左右各 5px 对称（文字在框内居中），
      点击箭头/面板滚轮翻页，候选点选、悬停高亮、空白点击不透传；
    - auxUp/auxDown 独立行；**aux-only（Shift 切中英的“拼/en”状态框）
      为紧凑小条：字号 12、内边距 6/3、文本水平+垂直居中，
      实测 “en” 框 29×27px；候选框默认贴光标下方，放不下才翻上方**；
      深色主题自适应。
  - fcitx 显示标识按宿主真实上报（Wayland=`wayland:*`、X11=`x11:*`），
    X11 不声明客户端候选（交给 fcitx 自身 UI）。
  - `textinput.HostChrome` 契约 + 两壳注入。
- 探针：`wayland-ime-candidate` PASS。

## VM 证据（GNOME Wayland）

- IBus：窗口移动 +208,+109 后输入 `nihao`：候选弹层跟随到新位置
  （截图 `ime2-cand3.png`），预编辑 `ni hao`、候选 `1.你好 2.你号…`；
  CSD 偏移 +30（trace `caret rel x=83 y=522`）。
- fcitx：默认 `WG_IME=fcitx` 下候选面板按 classicui 默认外观出现
  （横向 `1.你好…`，白底灰边、选中灰底白字、右下 next 箭头）；
  空格提交“你好”；鼠标点第二候选提交“你”；hover 高亮移动到
  第二项；点击 next 箭头翻页（prev/next 均可用）。截图
  `mature3-cand.png` / `mature3-hover.png` / `mature3-click.png` /
  `mature3-next.png`。

## 2026-12-19 复测反馈修复轮（用户逐条）

- **aux-only 状态框**（Shift 切中英“拼/en”）：此前 80px 最小宽大白框；
  改为紧凑条（字号 12、padX 6/padY 3、2px 边框，文本水平+垂直居中），
  实测 “en” 29×27px。
- **候选框位置**：默认贴光标下方（caret.bottom+4），下方放不下才翻上方。
- **Shift 切英文后点其它输入框跳回中文**：根因每次 Focus 都
  `Controller1.Activate`；改为每 IC 只 Activate 一次（新 IC/daemon
  重启重置标记）。VM A/B：CurrentIM 保持 keyboard-us，raw `abc` 不转拼音。
- **高亮居中**：高亮框 = 文本宽 + 左右各 5px 对称；左右翻页箭头在
  箭头区垂直居中；箭头改为 **fcitx classicui 同款实心三角**（12 行
  宽渐变），无可用变暗。
- **彩色 emoji**：FreeType CBDT 固定 strike（Noto Color Emoji 128；
  `FT_Select_Size` 选 strike，目标字号用 BGRA 预乘双线性缩放）+
  `FT_FACE_FLAG_COLOR` 面跳过灰度路径；合成修正：**预乘源不能再除
  255**（此前 41→0，整只 emoji 变黑）；字体回退链加
  `Noto Color Emoji`；Noto Color Emoji `hmtx advance=0` → emoji 基字符
  补 1em 步进（否则与下一候选项重叠）。候选面板与输入框 emoji 均彩色。
- VM 证据：`crop23a.png`（候选 `1. 😄  2. smiled…` 彩色且间距正确）、
  `crop23b.png`（空格提交后输入框内 😄 彩色、光标跟随）；trace
  `freetype: color: px=13 strike=128 slot ... mode=7`。
- 探针 `wayland-ime-candidate` 增彩色 emoji 静态护栏
  （FT_Select_Size/ColorGlyphMask/pixelModeBGRA/预乘合成/Noto 回退/
  1em advance），covers 增 freetype/textdraw/text 路径。
- VM 部署：`/tmp/wg/wg-input-final2` = final46（md5
  `1f55574cc7751ba553a98bb67c74ae1e`，整体输入回归 + X11
  HostDisplay/原点缓存/CaretRefresher + pixmap 双缓冲呈现），当前为
  X11+IBus 单实例供复测。

## 2026-12-19 输入整体回归收敛（补充）

- 候选面板 `UpdateClientSideUI` 改经 `RunOnUI` 投递（worker 不直接改
  presenter/UI 状态），补 args 长度与 b.focused 守卫。
- SSD（csd=0）路径先命中候选面板，不再把点击透传给编辑器；禁用页箭头
  不再可命中。
- text-input-v3 周边文本：`SetSurroundingText` 缓存并随 enable/enter
  重发；`delete_surrounding_text` 字节→rune 换算（CJK 3 字节≠3 字）；
  `text_change_cause=1`；`SurroundingSelectionProvider` 保留 Shift 反向
  选择 cursor/anchor。
- 回归：VM wl3（含 DeleteCJK）PASS；Wayland fcitx 7 候选/空格提交、
  IBus 候选、emoji、X11 fcitx 均 PASS；详见 docs/08 §13.7。
- **X11 IBus 候选错位修复**：GNOME 会话里 X11 壳进程同样带
  `WAYLAND_DISPLAY`，IBus/fcitx 曾据此误发 `SetCursorLocationRelative`
  （client 局部坐标，候选弹到左上）。改为按宿主 `HostDisplay`
  （`x11:<DISPLAY>`/`wayland:<name>`）判定；X11 用
  `SetCursorLocation` 绝对屏幕坐标（+`ScreenOrigin`）。VM 复测
  `caret loc x=200 y=556`、候选贴光标下方（screen-x11-ibus28cn.png）。
- 探针补 hostIsWayland/HostDisplay 静态护栏；IBus/fcitx 各加
  display 判定单测（t.Setenv 模拟 GNOME 双变量环境）。
- **窗口移动候选跟随**：X11 窗口原点变化（ConfigureNotify/wmctrl 移动）
  经 `CaretRefresher` 重发最近 caret（IBus/fcitx binding）；VM 实测
  移动后 `caret loc` 135,556→431,709，下一次按键更新后候选贴新光标
  （GNOME IBus 面板仅在下一次候选更新时重摆）。同轮修复 IME worker
  跨线程发 X11 请求造成的窗口空白（见 x11-xwayland-present progress）。
