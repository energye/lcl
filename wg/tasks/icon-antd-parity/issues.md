# Icon 已知问题登记

> 本任务按 antd 6.7.5 / @ant-design/icons 6.x 对现有 Icon 实现收口；实现过程中发现的问题在此登记。

## OPEN

（暂无）

## CLOSED

- ~~OPEN-ICON-D1~~：图标资产策略（架构取舍）→ 用户拍板 **官方 SVG 路径烘焙**（99 名 / 191 定义）。
- ~~OPEN-ICON-SPIN~~：Spin 800ms + loading 不自动 → loadingCircle **1s linear**；`Name=loading` 自动旋转；像素帧差+冻结开关。
- ~~OPEN-ICON-ROTATE~~：缺 rotate → `Rotate float32` deg 顺时针绕盒中心；像素 90° 横→竖中心不漂。
- ~~OPEN-ICON-THEME~~：单一线性近似主题 → 三主题 Outlined/Filled/TwoTone + 官方 icons-svg 4.6.0 路径（191 定义）。
- ~~OPEN-ICON-TWOTONE~~：缺 twoToneColor/全局 → `TwoToneColor []geom.Color` + `Set/GetTwoToneColor`（次色 generate 实测四色）。
- ~~OPEN-ICON-CUSTOM~~：缺自定义 component/SetPath → `Custom *IconShape`（SVG path/viewBox/fill/evenodd）；Heart/Panda 官方 demo 像素+spec。
- ~~OPEN-ICON-ICONFONT~~：缺 createFromIconfontCN → `Iconfont{Type,Sources,Shape,...}`（后者覆盖/Shape 优先/宿主 Symbols）；spec 覆盖满盒。
- ~~OPEN-ICON-SIZE~~：默认 Size=16 → `Size<=0` 取主题 Font.SizeBase 14（1em）。
- ~~OPEN-ICON-DOC-COUNT~~：实 99 名文档写 84 → parity/对齐卡/coverage/README/注释全部同步 99/191。
- ~~OPEN-ICON-DRAWDROP~~：Drawer/Dropdown 复用旧 `iconPainters` → 统一 `iconGlyphNode`；跨组件审计全 failed=0。
- ~~OPEN-ICON-SVG-ARC~~：`svgArcToCubics` sweep/largeArc sign 写反 → 部分官方路径解析巨块（Avatar user 铺满 → 绿底占比 0.000）；修 sign + 全资产 TightBounds 护栏单测；avatar/icon 审计全绿。
- ~~OPEN-ICON-SCOPE-99~~（用户反馈）：官方列表 498 基名/三风格只做了 99 → 全量烘焙 498 基名 / 848 定义（Outlined 447 / Filled 251 / TwoTone 150）；`IconNames` 498、`IconCatalog` 848；旧 99 名别名兼容。
- ~~OPEN-ICON-DEMO-MISMATCH~~（用户反馈）：示例效果与官方不一致 → 5 demo 改官方 Space gap8/默认 1em=14；iconfont/scripturl 符号改官方 Logout/FacebookFilled/Twitter/JavaScript/Java/Shopping/ShoppingCart/Python 形状（`symbols.go`）；「图标列表」卡改全量 848 项三风格带官方组件名（24px 图标）。
- ~~OPEN-ICON-GALLERY-PARITY~~（用户反馈轮 2）：示例「图标列表」排版/功能效果与官方 IconSearch 不一致 → `catalog.go` 官方 6 分类顺序 848 项（SSR 842 + 补 6 项）；`gallery.go` 重做 Segmented 过滤（全部/线框风格/实底风格/双色风格，官方内联图标）、搜索（占位「在此搜索 498 个图标，点击图标可复制代码」，按基名/组件名子串过滤）、6 列 136×100 网格/36px 图标/12px 等宽组件名、hover 主色底白字 scale1.3（TwoTone `#8ecafe`，0.3s ease-in-out）、点击复制 `<ComponentName />` + Copied! 2s；`widgets.Segmented.OptionIcons` 支持任意 option icon + `TestSegmentedOptionIcons`；spec 19 例/总 39 例 failed=0。
- ~~OPEN-ICON-GALLERY-VISUAL~~（用户真窗反馈轮 3，5 项）：① Segmented 图标与文字重叠 → `segmentItem` 内容"图标14+gap6+自然宽文本盒"对称居中；② 组件名单字母/不居中/离图标近 → 名称 AlignCenter 盒宽=tileW-8、完整 848 名、图标上下 margin 8；③ Copied! 不居中 → 全项主色覆层+全宽 AlignCenter 垂直居中；④ 所有卡不随窗口调整/浅色背景不一致 → doc 卡片 CrossStretch+舞台行 fillWidth、列表宽=StageWidth 6 列等分、浅色画布/舞台 #FFFFFF（暗色 #000/Surface）；⑤ examples 只消费 Icon（`widgets.Segmented` 布局在 widgets 根修，不改 Icon 语义）；`gallery_test.go` resize/居中/间距/白画布回归；spec 20 例/总 40 例 findings 110 failed=0。
- ~~OPEN-ICON-STICKY-BLEED~~（用户真窗反馈轮 5）：滚动/切换类型标签时吸顶工具栏被后方图标文本/类型文本穿透或残影 → 工具栏 `HitOpaque` 阻断指针穿透 + `TestGalleryStickyToolbarOpaque` 锁定吸顶与流内工具栏逐像素一致（滚动/切换实底/恢复全部，含底部留白带无后方 #555 像素）；文字穿透根因见 OPEN-ICON-TEXT-ORDER。
- ~~OPEN-ICON-TEXT-ORDER~~（用户真窗反馈轮 5/6 根因·通用渲染）：滚动/切换类型时后方分类名/图标名显示到吸顶工具栏前面重叠 → `composite/drawPicture` 形状整体光栅后文字再统一二遍，`textdraw` 只按 damage clip 遍历 OpDrawText、不遵守指令流裁剪/后续填充顺序，同一 picture 内（内容与固定层展平）文字被叠回白底之上 → 新增 `raster.OrderedTextBackend`（software 后端指令流位置回调）+ `textdraw.Painter.PaintCommand` + `composite.OrderedTextPainter`，`drawPicture`/`Draw` 优先有序回放（缺能力回退）；`ordered_text_test.go` 3 例 + `TestGalleryStickyToolbarOpaque` 增全偏移扫描；lcl 新尺寸整帧拷贝分离 `copyDamage` 保留 damage 记账。
- ~~OPEN-OVERLAY-OFFSCREEN-ANCHOR~~（轮 6 全量门禁 `audit:datepicker` 暴露·通用浮层）：`overlay.Resolve` 在首选方位 `fits` 命中后仍无条件 `shift` 夹回视口，锚点滚出视口上方时浮层被粘在视口顶 y=0 拦截对下方日期框的点击 → fits 后仅 `shiftCross` 夹副轴（主轴跟随锚点离屏），两侧放不下才 `shift`；新增 `TestResolveKeepsOffscreenAnchorAttached`；`datepicker --audit` failed=0。
- ~~OPEN-ICON-GALLERY-STICKY~~（用户真窗反馈轮 4，5 项+通用）：① 工具栏 sticky → `ui.FixedItem.Bound`+`Affix.Bound`+`Scroll.settleFixed` 容器底边 clamp，列表工具栏白底贴顶且滚出释放；② 顺序 → 图标列表默认首屏第 1 卡、5 demo 在下（audit ensureVisible 长页距离滚轮）；③ 搜索框溢出 → `measureNodeWidth` 实测 Segmented 宽算 searchW，gallery_test 断言不溢出/不重叠；④ 旋转 CPU 20%+ → host WM_PAINT 去 RequestFrame 忙循环 + `Recorder.Restart` 按实际指令数分配 + `nodeTicker` 可见性门控，真窗空闲 0.000s/3s、双旋转 4.25→0.64s/4s；⑤ 无动态图标 CPU 2% → 可见性门控滚出注销 Ticker；通用黑块 → win32/lcl Presenter 新尺寸 staged 整帧拷贝 + win32 WM_MOVE 标脏 + `TestPresenterNewStagedCopiesFullFrame`；gallery_test 增 sticky/搜索/6列/可见性动画断言；probe covers 28 文件。

## 保留差异（非缺陷，入对齐卡）

- 富 Node children / CSS className/prefixCls/style 其余属性 / DOM restProps（role/aria/tabIndex/事件）N/A。
- iconfont.cn 网络脚本加载：wg 无 DOM/网络脚本，改为宿主注入 `IconfontSource.Symbols`。
- 官方 SSR 分类列表 842 项缺 `CopyrightCircle*`/`DollarCircle*` 6 项（icons-svg 存在）：
  wg 补入网站通用图标（486）使总定义数=848；搜索为客户端基名/组件名子串过滤（同官方）。
- RTL 未做；既有 Alert/Result/Timeline 等仍按 Outlined 调用（各组件自身范围）。
