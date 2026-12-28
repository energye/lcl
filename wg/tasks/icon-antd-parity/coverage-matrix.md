# Icon 人工对比验收矩阵（antd 6.7.5 / @ant-design/icons 6.3.4）

> 基准：antd 6.7.5 `components/icon-cn.md`（5 demo + 图标列表 + API 全量）+ @ant-design/icons 6.3.4 源码 +
> @ant-design/icons-svg 4.6.0 + @ant-design/colors 8.0.1 + 本地缓存 `.cache/antd-icon/`（2026-12-26）。
> 反馈修订：官方全量 **498 基名 / 848 定义**（Outlined 447 / Filled 251 / TwoTone 150）+ 5 demo 效果对齐 + 图标列表对齐官方 IconSearch（Segmented 过滤、搜索、官方 6 分类顺序、6 列网格、hover、点击复制 Copied! 2s）。
>
> 图例：`已覆盖` / `部分` / `缺失` / `N/A`（仅 CSS 类/DOM 类属性与富 Node）。

## 功能域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| F1 | 三主题 Outlined/Filled/TwoTone | 已覆盖 | 848 定义（447/251/150）；`TestIconAssetCoverage`；`TestIconVisualThemes`；spec 三风格 | T1/T4 |
| F2 | 官方全量图标路径（498 基名 / 848 定义） | 已覆盖 | 烘焙 icons-svg 4.6.0；解析/外圆 bounds/紧凑 arc flag `TestIconSVGPathParser`；全资产 TightBounds 护栏；DotNet opacity .88 / XFilled evenodd；旧 99 名全部可解析 | T1 |
| F3 | spin 动画（1s linear） | 已覆盖 | `iconSpinPeriod==1s` `TestIconSpinSemantics`；250ms 帧差 `TestIconVisualSpin`；spec animate sync | T1/T4 |
| F4 | rotate（度，顺时针绕中心） | 已覆盖 | `TestIconVisualRotate`（minus 横→竖、中心不漂）；spec rotate 几何 | T1/T4 |
| F5 | loading 自动旋转（name===loading） | 已覆盖 | 无 Spin 注册 Ticker + 帧差；spec animate loading | T1/T3/T4 |
| F6 | twoToneColor（1/2 色 + 次色 generate） | 已覆盖 | `TestIconTwoToneGlobalAndPerIcon`（generate 精确值）；`TestIconVisualTwoTonePerIcon`；spec 6 色 | T1/T3/T4 |
| F7 | get/setTwoToneColor 全局语义 | 已覆盖 | Get 未显式次色 `[p]`/显式 `[p,s]`；默认 `#1677ff/#e6f4ff`；全局 pair 像素 | T1/T4 |
| F8 | 自定义 Icon（component 等价） | 已覆盖 | `Icon.Custom *IconShape`；Heart hotpink(14)/Panda 32 多色固定 fill；`TestIconVisualCustomShape`；spec | T1/T3/T4 |
| F9 | createFromIconfontCN 等价（type/多源覆盖/children 优先） | 已覆盖 | `Iconfont`；示例符号用官方 Logout/FacebookFilled/Twitter/JavaScript/Java/Shopping/ShoppingCart/Python；`TestIconfontResolution`/`TestIconVisualIconfont`；spec iconfont 3 + scripturl 4 | T1/T3/T4 |
| F10 | 1em 尺寸默认（Size<=0→14） | 已覆盖 | `TestIconDefaultsAndHitLabel`；spec basic/two-tone/custom/iconfont 均默认 14×14（Panda 32） | T1/T3 |
| F11 | currentColor（Color 零值主题 Text） | 已覆盖 | `TestIconVisualCurrentColor`（明/暗）；spec Text 色 | T1/T4 |
| F12 | 未知图标/主题/符号占位 | 已覆盖 | 橙块 24²/36²；`TestIconVisualThemes`/`TestIconVisualIconfont` | T1/T4 |
| F13 | IconNames（498 基名）/ IconCatalog（848 定义）排序稳定 | 已覆盖 | `TestIconAssetCoverage`（498/848/447/251/150 + 排序/唯一/可解析）；spec 447/251/150 计数 | T1/T3 |
| F14 | 示例图标列表对齐官方 IconSearch（首屏置前/过滤/搜索/6 分类/响应式 6 列/sticky/hover/点击复制） | 已覆盖 | `catalog.go` 官方 6 分类 848 项（91/54/45/21/151/486，SSR 842+补 6）；`gallery.go` 首屏第 1 卡、Segmented 过滤 4 态、搜索 smile 3 项/HeartFilled 1 项、6 分类标题/顺序、语义项高 100/图标 36 上下 margin8/名称盒 tileW-8 居中完整（宽随 StageWidth resize 1500>1100>760，整数 DIP 6 列）、搜索实测宽不溢出/不压 Segmented、工具栏 `Affix.Bound` sticky 贴顶/滚出释放、hover `#1677ff` 0.925/TwoTone `#8ecafe` 0.846、Copied! 垂直中心差 0.0/2s 复位；`TestSegmentedOptionIcons`、`TestGalleryFollowsViewportResizeAndLayout`、`TestGalleryLightCanvasMatchesAntdWhite`、`TestGalleryToolbarSearchFitsAndSticky`；spec 20 例 | T2/T3/T4 |

## 外观域

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| V1 | 三主题墨迹/官方路径一致 | 已覆盖 | `TestIconVisualThemes`（outlined/filled/twotone 主色计数、filled>outlined）；spec 色占比 | T4/T3 |
| V2 | 双色主/次色（默认 #1677ff/#e6f4ff、#eb2f96/#fff0f6、#52c41a/#f6ffed） | 已覆盖 | 像素计数 + spec 6 色占比（0.32–0.43） | T4/T3 |
| V3 | rotate 几何（90° 横→竖，中心不漂） | 已覆盖 | `TestIconVisualRotate` | T4 |
| V4 | spin 帧差（1s 周期 + WG_FREEZE_SPIN 冻结） | 已覆盖 | `TestIconVisualSpin`；spec animate（sync 峰值 66 / loading 33） | T4/T3 |
| V5 | 明暗主题 currentColor | 已覆盖 | `TestIconVisualCurrentColor` | T4 |
| V6 | 自定义 Shape 多色固定 fill | 已覆盖 | `TestIconVisualCustomShape`（红/蓝各 576 半幅）；spec Panda 3 色 | T4/T3 |
| V7 | 图标列表 hover/Copied 视觉（主色底白字/TwoTone `#8ecafe`/scale1.3/Copied 居中 2s） | 已覆盖 | spec colorRatio 0.925/0.846 + 移出 Surface 恢复 + Copied text/`centeredIn` 垂直中心差 0.0/2s absent；Controller 0.3s cubic-bezier(.42,0,.58,1) | T3/T4 |
| V8 | 卡片/舞台随窗口拉伸 + 浅色画布 #FFFFFF（暗色 #000/Surface）+ Segmented 图标文字不重叠/名称居中 | 已覆盖 | `TestGalleryFollowsViewportResizeAndLayout`（6 列、项宽 resize、中心对齐、gap 8、名称盒）、`TestGalleryLightCanvasMatchesAntdWhite`（像素 #FFFFFFFF）、`TestSegmentedOptionIcons`（gap 6/左右对称）、`doc/page.go` CrossStretch+fillWidth | T2/T4 |
| V9 | 工具栏 sticky（限列表容器/不透明无穿透残影）+ 搜索框不溢出 + 旋转动画可见性启停（空闲 0 帧泵）+ 窗口 staged/MOVE 黑块修复 | 已覆盖 | `TestGalleryToolbarSearchFitsAndSticky`（search≤bar、track≤search、贴顶、滚出释放）、`TestGalleryStickyToolbarOpaque`（吸顶 vs 流内工具栏逐像素一致，滚动/切换实底/恢复全部，白底带无后方文本）、`TestSpinTickerOnlyWhenVisible`（首屏无帧泵/滚入启动/滚出停止）、真窗实测空闲 0.000s/3s、双旋转 4.25→0.64s/4s；`TestPresenterNewStagedCopiesFullFrame`；host WM_PAINT 去 RequestFrame、Restart 容量、Affix.Bound、bar HitOpaque | T2/T4 |

## 示例域（官方 5 demo 映射 + 图标列表）

| 官方 demo | wg 卡 | 状态 | 说明 |
|---|---|---|---|
| basic 基本用法 | 基本用法 | 已覆盖 | 官方 Space gap8/默认 14：HomeOutlined/SettingFilled/SmileOutlined/Sync spin/Smile rotate180/Loading 自动；spec 6 例 |
| two-tone 多色图标 | 多色图标 | 已覆盖 | 官方 Space gap8/默认 14：SmileTwoTone 默认、HeartTwoTone #eb2f96、CheckCircleTwoTone #52c41a；spec 4 例 |
| custom 自定义图标 | 自定义图标 | 已覆盖 | 官方 Space gap8：Heart hotpink(默认 14)/Panda 32 多色/内置 Home ×2；spec 3 例 |
| iconfont 使用 iconfont.cn | 使用 iconfont.cn | 已覆盖 | 官方 Space gap8/默认 14：宿主 Symbols=官方 Logout/FacebookFilled(#1877F2)/Twitter；spec 3 例 |
| scripturl 多资源 | 使用 iconfont.cn 的多个资源 | 已覆盖 | 两源 icon-shoppingcart 后者覆盖（ShoppingOutlined→ShoppingCartOutlined，0.429）；官方 JS/Java/Python 图形；Space gap8/默认 14；spec 4 例 |
| 图标列表（官方 IconSearch 页面） | 图标列表 | 已覆盖 | `gallery.go`+`catalog.go`：Segmented 全部/线框风格/实底风格/双色风格（官方内联风格图标，不重叠对称居中）+ 搜索框（占位「在此搜索 498 个图标，点击图标可复制代码」）+ 官方 6 分类顺序 848 项（网站通用 486：SSR 842+补 6）响应式 6 列等分（宽随 StageWidth）、项高 100、图标 36px 上下 margin 8、12px 等宽组件名居中完整；hover 主色底白字图标 scale1.3（TwoTone `#8ecafe`，0.3s ease-in-out）；点击写剪贴板 `<ComponentName />` + 全项居中 Copied! 2s；doc 卡片/舞台拉伸、浅色画布与舞台 #FFFFFF；spec 20 例；`TestSegmentedOptionIcons`/`gallery_test.go` |

## API 域（官方 docs 全量）

| ID | 项 | 状态 | 证据 / 说明 | 归属 |
|---|---|---|---|---|
| A1 | 通用：rotate | 已覆盖 | `Rotate float32`；像素 rotate + spec | T1/T4 |
| A2 | 通用：spin（默认 false） | 已覆盖 | `Spin bool` 1s linear + loading 自动；单测/像素/spec animate | T1/T3/T4 |
| A3 | 通用：style（fontSize/color） | 已覆盖 | fontSize→`Size`（1em=14）；color→`Color`（currentColor）；其余 CSS N/A | T1/T4 |
| A4 | 通用：twoToneColor（string\|[string,string]） | 已覆盖 | `TwoToneColor []geom.Color`；单/双色 + generate | T1/T4 |
| A5 | 通用：className | N/A | CSS 类体系无（`HitLabel` 为 wg 审计扩展） | — |
| A6 | 自定义：component | 已覆盖 | `Custom *IconShape`（ViewBox/Paths/Fill/EvenOdd） | T1/T4 |
| A7 | 自定义：rotate/spin/style | 已覆盖 | 复用 Icon 字段 | T1 |
| A8 | SVG props：fill/width/height | 已覆盖 | currentColor / 1em → Color/Size；IconPath.Fill 固定色 | T1/T4 |
| A9 | SVG props：className/style | N/A | CSS/DOM | — |
| A10 | 全局：getTwoToneColor/setTwoToneColor | 已覆盖 | `GetTwoToneColor`/`SetTwoToneColor`；单/双色 calculated 语义 | T1/T4 |
| A11 | iconfont：scriptUrl（string\|string[]） | 已覆盖 | `Sources []IconfontSource` 数组后者覆盖重名 | T1/T3/T4 |
| A12 | iconfont：extraCommonProps | 已覆盖 | Iconfont 公共字段（Size/Color/Rotate/Spin/TwoToneColor） | T1 |
| A13 | iconfont：type / children 优先 | 已覆盖 | `Type` / `Shape`（Shape 优先） | T1/T4 |
| A14 | 主题后缀命名（Outlined/Filled/TwoTone） | 已覆盖 | `Theme IconTheme` + kebab Name 对照 | T1/T3 |
| A15 | restProps（DOM role/aria/tabIndex/onClick 等） | N/A | DOM 属性/事件 | — |
| A16 | 富 Node children | N/A | 字符串名/Shape/Widget 表达 | — |
| A17 | 图标列表（官方 498 基名 / 848 定义） | 已覆盖 | `IconNames` 498 基名；`IconCatalog` 848 定义（447/251/150）；旧 99 名别名兼容；示例「图标列表」三风格带名 | T1/T3/T5 |

## 待办概览

- 全部完成（反馈修订轮任务 CLOSED，全量门禁 PASS tree=`206cf66d`）；停点：用户真窗复验 → 本轮提交授权。
