# Avatar 覆盖矩阵（T0 基线）

> 图例：✅已覆盖 / 🟡部分 / ❌缺失 / N/A 不适用（wg 无对应能力）
> 验证手段：单测（widgets）/ 真窗审计（--audit spec）/ 像素采样 / 数值几何

## 功能域

| 功能点 | 官方语义（5.29.3） | 现状 | 差距 | 验证手段 |
|---|---|---|---|---|
| 尺寸-数值 | size={number}，宽高=number | ✅ 有（Size） | 字号 0.375×size 错（应 18/size÷2） | 单测+审计几何 |
| 尺寸-命名 | small=24/default=32/large=40 | ❌ 无 | 新增 SizePreset（D2） | 单测+审计几何 |
| 尺寸-响应式对象 | xs..xxl 断点 | N/A | wg 无 useBreakpoint；按 Viewport 自选（D11） | 文档标注 |
| 文字-完整渲染 | children 全文本 | ❌ 截首字符 | 去截断，FullText 删除（D3） | 单测（Src 全文） |
| 文字-gap 缩放 | (size-2gap)/文字宽 | ❌ 无 | scene.Transform 绕中心缩放（D3） | 单测（矩阵值） |
| 字号-命名 | 文字 14、图标 14/18/24 | ❌ 无 | 按档位（D2，5x 实测） | 单测 |
| 字号-数值 | 文字 18、图标 size/2 | ❌ 0.375/0.5 | 按官方 JSX 双通道（D2） | 单测 |
| 形状 | circle/square，半径 6/8/4 | ❌ 仅圆形 | 新增 Shape（D4） | 单测+方角像素 |
| 颜色-默认 | colorTextPlaceholder 底+colorTextLightSolid 字 | ❌ 灰 #F0F0F0+深字（台账结论错误） | token 修正（D1/D5） | colorRatio 审计 |
| 颜色-自定义 | style 覆盖底/字 | ✅ Color/TextColor | 保留（不自动反色） | colorRatio 审计 |
| 图片 | src（string/元素），圆形裁剪 | ✅ Src image.Image 圆形 | 方形裁剪+1px border-box 内缩（D6） | 像素+审计 |
| 图标 | icon ReactNode，尺寸档 | ✅ Icon 组合复用 | 字号档位修正 | 单测 |
| 优先级 | src>img元素>icon>children | ✅ Src>Icon>Text | 保持 | 单测 |
| onClick | 支持 | ❌ 无 | 新增 OnClick（D8） | 单测点击 |
| Group-children | 任意子元素（Tooltip/链接） | ❌ []*Avatar | Children []ui.Widget（D9） | 单测+审计 |
| Group-重叠 | margin-inline-start:-8 | ❌ 间距 2 | -8 负边距（D9） | 审计 xDelta |
| Group-组边框 | 1px colorBorderBg（重叠分隔环） | ❌ 无 | 组上下文边框（D9） | 像素+单测 |
| Group-size/shape 上下文 | AvatarContext 下传 | ❌ 无 | 作用域 Inherited（D9） | 单测 |
| Group-max | max.count 截断+尾项 | 🟡 Max int | count 全等语义+样式子集（D9） | 单测+审计文本 |
| Group-max 浮层 | 隐藏成员 Popover（hover/click） | ❌ 无 | hover 100ms/click+内容（D10） | overlay 审计 |
| Group 浮层间距 | 内容 4px、portal 无组边框 | ❌ 无 | 按官方（D10） | 单测 |

## 外观域

| 外观点 | 官方值 | 现状 | 差距 |
|---|---|---|---|
| 底色 | rgba(0,0,0,.25)→#BFBFBF | #F0F0F0 | T1 修正 |
| 字色 | #FFF | 深字 | T1 修正 |
| 圆角-圆 | 50% | ✅ | — |
| 圆角-方 | 6/8/4（base/lg/sm；数值 6） | ❌ | T2 |
| 组重叠 | -8 | 2px 间隙 | T3 |
| 组边框 | 1px #FFF（Surface） | 无 | T3 |
| 尾项样式 | max.style（#FDE3CF/#F56A00 等） | 自造深字 | T3 |

## 示例与验收域

| 官方 demo | 现状 | 计划 |
|---|---|---|
| basic 基本（圆/方 × 5 档图标） | 🟡 仅三档文字 | T5 重写 |
| type 类型（icon/text/USER/图片/自定义色） | 🟡 部分（无 USER/自定义浅底） | T5 重写 |
| dynamic 自动调整字符大小（按钮切文本+gap） | ❌ | T5 新增 |
| badge 带徽标的头像 | ❌ | T5 新增（Badge 组合） |
| group Avatar.Group（max/popover/large/square/Tooltip） | 🟡 基础组无 max 浮层/上下文 | T5 重写 |
| responsive 响应式尺寸 | N/A | 文档标注（D11） |
| fallback 图片不存在时（debug） | N/A | 宿主解码回退（D11） |
| toggle-debug 隐藏对齐（debug） | N/A | 无 display:none 语义 |
| component-token（debug） | N/A | 主题 token 全局 |

## API 域

| 官方属性 | wg 落点 |
|---|---|
| shape | Avatar.Shape（AvatarShape） |
| size（number/预设） | Avatar.Size + Avatar.SizePreset |
| gap | Avatar.Gap（默认 4） |
| src / icon / children | Avatar.Src / Avatar.Icon / Avatar.Text |
| onClick | Avatar.OnClick |
| alt/srcSet/draggable/crossOrigin/onError | N/A（D11） |
| Group max.count/style | AvatarGroup.Max / MaxColor / MaxTextColor |
| Group max.popover | AvatarGroup.MaxPopoverTrigger / MaxPopoverPlacement |
| Group size/shape | AvatarGroup.Size / SizePreset / Shape |
| Group children | AvatarGroup.Children []ui.Widget |
