# Avatar antd 对齐（尺寸/形状/色彩/字符缩放/头像组浮层）· 组件开发计划

> 状态：NEW（T0 基线审计完成：现状 4 段 12 例全绿，但与官方语义存在系统性差异）
>
> 仓库：`E:\app\workspace\lcl`，Go module：`github.com/energye/lcl`
>
> 主组件：`wg/widgets/display.go`（Avatar / AvatarGroup）
>
> 关联：`wg/theme/theme.go`（TextPlaceholder/OnPrimary/Surface）、
> `wg/widgets/icon.go`（Icon 组合复用）、`wg/widgets/nav.go`（Tooltip）、
> `wg/widgets/dropdown.go`（hover 浮层延迟隐藏先例）、
> `wg/examples/avatar/`、`docs/wg-engine/antd-parity.md`、
> `docs/wg-engine/coverage-audit.md`、`docs/wg-engine/alignment-cards/avatar-*.md`
>
> 基准：**antd 5.29.3** `components/avatar/{Avatar.tsx,AvatarGroup.tsx,AvatarContext.ts}` /
> `style/index.ts` 与官方 demo（basic / type / dynamic / badge / group；
> responsive / fallback / toggle-debug / component-token 为 debug/token demo）
> + 5x.ant.design 真实计算样式实测复证。

---

## 0. 新会话先读

1. 本文件；
2. `wg/widgets/display.go` 的 Avatar/AvatarGroup（现状：首字符截断、命名尺寸缺失、默认色错误）；
3. `wg/widgets/control.go`（controlBase/tapHandler/attach）；
4. `wg/widgets/dropdown.go`（hover 浮层：Enter 显示 + 100/150ms 离开延迟 + 浮层内悬停保持）；
5. `wg/widgets/badge`（Badge.Child 包裹）与 `wg/examples/avatar/{main.go,spec.json}`；
6. `docs/wg-engine/antd-parity.md` Avatar 行与「第十九轮」历史结论（**默认色结论错误，本轮勘误**）。

### 已确认的规格边界（决策，先冻结再实现）

- **D1 基准**：antd 5.29.3 源码 + 官方 5x 站点计算样式。历史台账
  「默认 Avatar 灰底 #F0F0F0 + 深色文字（colorFillTertiary + colorText）」
  与源码不符：官方 `avatarBg = colorTextPlaceholder`（rgba(0,0,0,.25)，
  白底实色等价 #BFBFBF）、`avatarColor = colorTextLightSolid`（#FFF）。
  5x.ant.design 实测（暗色站点）bg=rgba(255,255,255,.25)+color=#FFF，
  token 语义一致。**本轮按 token 修正并在台账勘误。**
- **D2 尺寸模型**：`Size float32`（antd size={number}，0=未设）+
  `SizePreset AvatarSize`（Unset/Small 24/Default 32/Large 40）。
  解析顺序：自身数值 > 自身预设 > Group 上下文 > 默认 32。
  字号照抄官方 JSX/CSS 双通道：
  - 命名尺寸：文字 `fontSize` 14（三档相同）；图标 14/18/24（sm/default/lg）；
  - 数值尺寸：文字 18（**固定 18，非 size 比例**）；图标 size/2。
  5x 站点实测复证：40(large) 文字 14px；40(数值)「USER」18px + scale0.727；
  64 图标 32px；14 图标 7px。
- **D3 文字渲染**：官方渲染**完整 children**（不做首字符截断），超出时按
  `gap` 缩放：`gap*2 < size && 文字宽 > size-2*gap` →
  `scale = (size-2*gap)/文字宽`，CSS `transform: scale()` 绕中心。
  wg 用 scene.Transform + geom.ScaleUniform（TransformOrigin 默认中心）。
  删除 `FullText`（"+N" 走完整文本自动成立）。
- **D4 形状**：`Shape AvatarShape`（Circle 默认 / Square）。方形圆角按
  尺寸档：base 6 / LG 8 / SM 4；数值尺寸恒 6（无 -lg/-sm class）。
  图片头像同形状裁剪（圆 50% / 方 6/8/4）。
- **D5 颜色**：默认底 `TextPlaceholder`、默认字/图标 `OnPrimary`
  （=colorTextLightSolid）；显式 `Color` 不自动反色（官方由宿主
  style 指定 color，demo type 图三给了显式浅底深字样例）。图片头像
  底色透明。
- **D6 图片**：`Src image.Image` 保持（宿主解码注入）；按 antd
  border-box 语义内缩 1px（透明边框），组内 1px 边框画在 0–1px 环带。
- **D7 图标**：组合复用 Icon 组件，尺寸按 D2 档位，颜色=字色。
- **D8 OnClick**：新增（官方 onClick），标准 tap 语义；无 hover/focus 视觉。
- **D9 Group**：`Children []ui.Widget`（官方 children，支持 Tooltip/链接
  组合）；相邻子项 `margin-inline-start: -8`（后绘者盖前者，CSS 盒序）；
  组内全部头像 1px 边框 `colorBorderBg`（=wg Surface，重叠分隔环）；
  组尺寸/形状经 BuildContext.Inherited 作用域下传（包裹组件自动继承，
  官方 AvatarContext 等价）；尾项 Avatar "+N"（`max.count` 全等语义：
  count<=0 或 >=n 不截断）、`MaxColor/MaxTextColor`（max.style 子集）。
- **D10 Group 浮层**：`max.popover` 等价——隐藏成员在浮层中显示；
  默认 hover 触发（antd mouseLeaveDelay 0.1s：离开延迟 100ms，进入浮层
  取消定时器——Dropdown 同款机制），可配 Click；placement 默认 top；
  白卡 12 内距/圆角 8/次级阴影/min 宽 177（官方 Popover 默认值）；
  隐藏成员在浮层中**不带组边框**（官方 portal 不在 group DOM 内）。
- **D11 明确不支持（如实标注）**：响应式 size 对象（wg 无 useBreakpoint/
  ConfigProvider；等价做法=按 Viewport 自选 Size）、alt/srcSet/crossOrigin/
  draggable/onError（无 DOM，Src 为已解码位图，错误回退由宿主负责）、
  RTL、max.popover 富 props 透传（仅 placement/trigger 子集）。
- **D12 API 破坏性变更（仅示例/测试消费）**：`AvatarGroup.Avatars []*Avatar`
  → `Children []ui.Widget`；删除 `FullText`；新增 `SizePreset/Shape/Gap/
  OnClick`；`AvatarGroup` 新增 `Size/SizePreset/Shape/MaxColor/MaxTextColor/
  MaxPopoverTrigger/MaxPopoverPlacement`。示例/单测/spec 同步重写。
- **D13 性能**：Build 只做文本排版（引擎 LayoutText 缓存命中）+ O(1) 计算；
  100 实例 mount/首帧 ≤50ms、稳态帧 ≤2ms、失效重绘 ≤16ms、浮层开 ≤16ms。

### 差异 → 任务映射（T0 审计清单）

| # | 差异（官方 → 现状） | 任务 |
|---|---|---|
| 1 | 默认色：TextPlaceholder 底+白字 → 灰 #F0F0F0 底+深字（错误） | T1/T2 |
| 2 | 文字完整渲染+gap 缩放 → 截首字符（USER→U） | T1 |
| 3 | 命名尺寸 small24/default32/large40+字号 14/18/24 → 仅数值+0.375size | T1 |
| 4 | 数值尺寸文字 18/图标 size/2 → 统一 0.375/0.5 size | T1/T2 |
| 5 | shape circle/square（6/8/4） → 仅圆形 | T2 |
| 6 | Group children 组合（Tooltip/链接） → []*Avatar 固定 | T3 |
| 7 | Group -8 重叠+1px 白色组边框 → 仅 2px 间距、无边框 | T3 |
| 8 | Group size/shape 上下文继承 → 无 | T3 |
| 9 | max.count+max.style+隐藏成员浮层 → Max int+自造深字尾项、无浮层 | T3/T4 |
| 10 | onClick → 无 | T1 |
| 11 | 示例 4 卡（三档/图片/图标/组） → 官方 5 demo 形态缺失（basic/type/dynamic/badge/group） | T5 |
| 12 | 台账固化错误默认色（第十九轮结论） | T6 |

### 工程约束

- 先 RED 后实现；每轮聚焦回归，T8 跑全量门禁；
- 示例/审计走真实组件路径（真实 hover/点击，合成位图=宿主解码等价）；
- 不加新定时器种类（uiTimer/PostUI 既有通道）；不引第三方依赖；不改无关组件；
- 视觉判定用数值/token/像素占比，不以截图作依据；
- 每轮结果追加 `progress.md`。

---

## 1. 任务总表

| ID | 优先级 | 任务 | 依赖 | 主要产出 |
|---|---|---|---|---|
| T0 | P0 | 规格冻结与现状基线 | 无 | 本文件、coverage-matrix、progress 基线；parity 行改「部分」 |
| T1 | P0 | Avatar 核心重写（尺寸/字号/文本缩放/颜色/OnClick） | T0 | `display.go`、`avatar_test.go` |
| T2 | P0 | 形状/图片/图标渲染 | T1 | 视觉像素用例 |
| T3 | P0 | AvatarGroup 重写（上下文/重叠/边框/尾项） | T1 | `display.go`、`avatar_group_test.go` |
| T4 | P1 | Group max 浮层（hover/click） | T3 | 浮层用例 |
| T5 | P0 | 示例与 spec 重写（官方 5 demo） | T2–T4 | `examples/avatar/`、`--audit` PASS |
| T6 | P1 | 文档与台账同步（含勘误） | T5 | parity/coverage/对齐卡/README |
| T7 | P1 | §6A 性能与压力 | T4 | `avatar-perf-100` 探针 |
| T8 | P0 | 全量门禁与任务收口 | 全部 | diag 矩阵、110 审计、四目标、verify→close |

---

## 2. 任务详情

### T0 · 规格冻结与现状基线

**步骤**：跑 `go test ./wg/widgets -run 'TestBadgeTagAvatar'`（绿）；
`go run ./wg/examples/avatar --audit`（pages=3 failed=0 基线）；建
coverage-matrix；parity Avatar 行改「部分」并写明缺口；确认主题 token
映射（TextPlaceholder/OnPrimary/Surface）与 Inherited/overlay/Transform
能力。

**验收**：矩阵无空白；基线存档；生产代码零改动。

### T1 · Avatar 核心重写

**步骤**

1. 新增 `AvatarSize`（Unset/Small/Default/Large）、`AvatarShape`、
   字段 `SizePreset/Shape/Gap/OnClick`；删除 `FullText`。
2. 尺寸解析（D2）与字号（命名 14 / 数值 18；图标 14/18/24 / size/2）。
3. 文本：完整渲染 + gap 缩放（D3，scene.Transform 绕中心）。
4. 颜色（D5）与 OnClick（tapHandler+attach 非聚焦）。
5. 单测：尺寸/字号/缩放矩阵（"USER"@40→scale 32/宽）、颜色 token、
   全文本、优先级 Src>Icon>Text、OnClick 触发一次。

**RED**：scale 公式、数值 18/命名 14、默认色、全文本——先红后绿。

### T2 · 形状 / 图片 / 图标

1. Square 圆角 6/8/4（数值恒 6）；图片按形状裁剪 + 1px 内缩 +
   组边框环带。
2. 图标尺寸档（命名冒烟：默认 18、large 24、small 14；数值 size/2）。
3. 像素用例：圆/方角落采样（方角为底色、圆角为页面底）、自定义底色
   #FDE3CF/#F56A00 采样、白色图标墨迹占比随 size 单调。

**验收**：`go test ./wg/widgets -run 'TestAvatar'` 全绿。

### T3 · AvatarGroup 重写

1. `Children []ui.Widget`；组作用域 ctx（Inherited 键 `avatarCtxKey`）：
   尺寸/形状/组边框色。
2. 相邻 -8 重叠（SetMargin 负左距；Flex 顺序绘制后盖前）。
3. 尾项：`Max`（count 全等语义）、MaxColor/MaxTextColor。
4. 单测：重叠 x 序列（0,24,48）、边框 1px Surface、上下文继承与子覆盖、
   Max 0/等于/超出、尾项文本"+N"、包裹 Tooltip 仍继承。

### T4 · Group max 浮层

1. hover 触发（Enter 显示、Leave 100ms 延迟隐藏、浮层 Enter 取消）、
   Click 触发（点击 toggle + OutsideClick 关闭）。
2. 浮层内容：隐藏成员行（间距 4、不带组边框、继承 size/shape）。
3. 白卡（12 内距/圆角 8/次级阴影/min 宽 177）、placement 配置。
4. 单测（headless overlay）：href hover→overlay count 1、内容文本、
   click 触发 toggle、关闭后 count 0。

### T5 · 示例与 spec 重写（官方 demo 映射）

1. **基本**：圆/方两行各 5 档（64/large/default/small/14 图标）。
2. **类型**：icon/文本 U/USER@40（全文本+缩放）/图片×2/自定义浅底深字/
   自定义绿底图标。
3. **自动调整字符大小**：包级状态 Avatar(large) + ChangeUser/changeGap
   两按钮（UserList U/Lucy/Tom/Edward、ColorList、GapList 4/3/2/1）。
4. **带徽标的头像**：Badge count=1 / dot 包裹 square 头像。
5. **Avatar.Group**：基础组（图片/K/工具提示图标/主色图标）、max.count=2+
   尾项样式（#FDE3CF/#F56A00）、size=large、click 触发、square 组。
6. spec：5 段用例（尺寸几何、方角/圆角像素、默认 token 色、尾项文本与
   底色、重叠 xDelta、组边框、hover 浮层 overlay+内容、动态文本切换、
   badge 存在/文本）。
7. `--audit` 全绿；README 行更新。

### T6 · 文档与台账同步

- `antd-parity.md` Avatar 行重写 + 勘误「第十九轮」错误结论；
- 新增 `alignment-cards/avatar-parity.md`（尺寸/字号/缩放/颜色/组语义、
  与官方差异清单、N/A 理由）；
- `coverage-audit.md` Avatar 条目更新；demo `What/API` 行同步。

### T7 · §6A 性能与压力

- `TestProbeAvatar100`（gateprobe）：100 实例（混合圆/方/图标/文本/组）
  mount+首帧、稳态 20 帧 P95、单实例失效重绘、组浮层开（hover）计时；
- 注册 `avatar-perf-100` 到 `wg/gate.probes.json`（covers=全部改动文件）。

### T8 · 全量门禁与任务收口

`go build/vet/checkdeps/test ./wg/...`、wg-diag 全矩阵、110 窗真窗审计、
四目标交叉编译、`git diff --check`；`wg-gate task verify → run → close`；
**停：等用户真窗复验与提交授权。**

---

## 3. 引擎设计要点（实现契约）

```
Avatar.Build:
  actx := inherited avatarCtx{num,preset,shape,inGroup,border}  // Group 作用域
  size,preset := resolve(a.Size,a.SizePreset,actx)             // D2
  font/iconSize := class(size,preset)                          // 14/18/24 或 size/2
  fill/fg := Color||TextPlaceholder, TextColor||OnPrimary
  box := Box{Fill, Radius: circle? s/2 : radius(preset), Border: inGroup? Surface:0}
  content:
    Src   → CustomPaint: Clip(圆/方) + DrawImage(内缩1) + 组边框环
    Icon  → Icon{Size: iconSize, Color: fg} 居中
    Text  → layout@font; scale=min(1,(s-2gap)/w); Transform(scale) 居中
  OnClick → tapHandler + attach(canFocus=false)

AvatarGroup.Build:
  ctx2 := *ctx; ctx2.Inherited = scoped(avatarCtxKey → {group size/shape, border Surface})
  row := Flex(H, 0); for i, child: n := buildChild(&ctx2, child); i>0 → SetMargin(-8,0,0,0)
  if Max<len: tail := Avatar{Text:"+N", MaxColor...}（同 ctx2）；hover/click 浮层
  popover content: Flex(H, 4) of hidden children built with inGroup=false
```

- 缩放用 scene.Transform（合成期 TransformLayer 精确缩放，等价 CSS
  transform: scale；不做二次排版近似）。
- 组上下文只经 Inherited 作用域传递，不改全局 SetInherited。
- hover 浮层复用 Dropdown 机制（uiTimer 延迟 + 内容 Enter 取消），
  不新增定时器种类。

## 4. 明确不做 / 已知差异（写进文档）

1. 响应式 size 对象（D11）：用 Viewport 自选 Size 替代。
2. alt/srcSet/crossOrigin/draggable/onError：无 DOM；Src 为已解码位图。
3. RTL、ConfigProvider componentSize、prefixCls/style/className：wg 无此体系。
4. `max.popover` 富 props：仅 placement/trigger。
5. max.style 仅取底色/字色子集（cursor 等无 DOM 语义）。

## 5. 每轮命令与门禁

```bash
go test ./wg/widgets -run 'TestAvatar' -count=1
go run ./wg/examples/avatar --audit
# 收口（T8）
go build ./wg/... && go vet ./wg/... && go run ./wg/internal/checkdeps
go test -count=1 ./wg/...
go run ./wg/cmd/wg-gate run
```

## 6. 交接

- 每轮开始先读本文件 + `progress.md` 最新一节；
- 新差异按 `OPEN-*` 记入 `issues.md`，确认后归入对应 T；
- 真窗复验由用户执行（官方 demo 逐项），通过后提交。
