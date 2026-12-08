# Button antd 对齐问题账（issues）

> 规则：本轮必须修复的问题修复后标 CLOSED 并留证据；D11 范围外差异标
> KNOWN（台账如实标注，不阻塞本轮）。

## 本轮修复（全部 CLOSED）

| ID | 现象（对照官方 5.29.3） | 修复 | 状态 | 证据 |
|---|---|---|---|---|
| OPEN-1 | danger+disabled 被 dangerize 覆盖成危险色 | dangerize 对 StatusDisabled 直返 | CLOSED | TestButtonDangerStates（四型禁用灰/无底）+ TestButtonVisualDisabledDanger |
| OPEN-2 | danger outlined/dashed hover 底 #FFF2F0、边框 #FF7875 | 底白 + 边框 DangerBorderHover（新 token #FFA39E/#7E2E2F） | CLOSED | TestButtonDangerStates + spec「Danger Default hover 边框转 colorErrorBorderHover」 |
| OPEN-3 | danger text hover/active 无底色；active fg 错 | hover 底 DangerBg；active 底 DangerBgActive 且 fg 保持 DangerHover | CLOSED | TestButtonDangerStates + 像素 TestButtonVisualDangerBg + spec「Danger Text hover 底色」 |
| OPEN-4 | 禁用底 #FAFAFA | SurfaceDisabled #F5F5F5 | CLOSED | ui_test 断言 + spec 禁用 tol=3 |
| OPEN-5 | 两字中文 0.34em 自排版 | 官方机制：插 1 个 ASCII 空格（实测无 letter-spacing） | CLOSED | TestButtonTwoCNChars/Geometry + spec 宽度差两例 |
| OPEN-6 | 无 autoInsertSpace 开关 | `AutoInsertSpace *bool`（nil=true） | CLOSED | 同上 + 示例「两字中文自动空格」卡 |
| OPEN-7 | 三类按钮阴影缺失 | ControlOutline/ControlTmpOutline/ErrorOutline + BoxSpec.Shadow dy2 | CLOSED | TestButtonShadow + 像素 TestButtonVisualShadow（混合色 Δ≤2） |
| OPEN-8 | 图标颜色不随态 | 统一取 st.Foreground（currentColor） | CLOSED | TestButtonLoadingIcon/GhostColors |
| OPEN-9 | large 圆角 6 | StyleOf large→Radius.LG(8) | CLOSED | ui_test + TestButtonGeometry |
| OPEN-10 | 圆钮按 padding 算宽 | padding0 + minWidth=控件高 | CLOSED | TestButtonGeometry（A=32×32）+ spec circle-A |
| OPEN-11 | text/link 无透明边框（窄 2px） | bw=1 恒占位 | CLOSED | TestButtonGeometry（Text 宽=内容+32） |
| OPEN-12 | loading 对象形态缺失 | LoadingDelay（uiTimer 延迟）+ LoadingIcon | CLOSED | TestButtonLoadingDelay/LoadingIcon + spec 加载延迟/自定义图标段 |
| OPEN-13 | loading 光标 NotAllowed | hit.Cursor=CursorArrow（显式箭头，自检认可） | CLOSED | TestButtonHitStates |
| OPEN-14 | Block 在纵向容器塌成 0×0（真窗复验） | 引擎 `SetFillWidth`（CSS width:100%）+ Button 改用它 | CLOSED | scene `TestFillWidth` + TestButtonGeometry + spec「Block 占满父宽」 |
| OPEN-15 | "+" 图标墨迹偏右下（真窗复验） | 移除缩放前 `Translate(1,1)`（24px +0.5px 偏移） | CLOSED | 像素 TestButtonVisualIconCentered（质心 12.5→11.5） |
| OPEN-16 | 尺寸行 Small/Large 顶对齐（示例） | 行 `CrossCenter`（antd Space 习惯） | CLOSED | spec「Small 与 Large 垂直居中」vAlign |
| OPEN-17 | Block 拉伸后文本贴左（真窗复验追加） | 内容行改布局级居中（Flex MainCenter+CrossCenter+FillWidth，盒 AlignCenter） | CLOSED | TestButtonGeometry 文本中心断言（Block/固定宽 x±0.5） |

## R6 · Wave 点击波纹（2026-12-08 用户点名补齐）

| ID | 项 | 实现 | 状态 | 证据 |
|---|---|---|---|---|
| OPEN-18 | antd Wave 效果 | 6px 光晕（0.4s EaseOutCirc 扩散 + 透明度尾巴截断 1.2s）；CustomPaintNode + Ticker 伤害区重画 + `SetPaintOverscan` 扩边 | CLOSED | wave_test.go 像素三断言（150ms 环带/环外纯白/过期零残留） |
| OPEN-19 | 开关（antd ConfigProvider wave.disabled） | `theme.Data.NoWave`（零值=启用；ThemeProvider 子主题 = 嵌套 ConfigProvider） | CLOSED | TestWaveNoWaveSwitch |
| OPEN-20 | Button 挂接 | activate 触发；text/link/loading/禁用排除（antd Wave disabled={innerLoading}） | CLOSED | TestWaveButtonExclusions + 真窗 spec 外环带 colorDelta |
| OPEN-21 | Checkbox/Radio/Radio.Button/Switch 挂接 | Checkbox 仅勾上向 quick 0.3s；Radio（含按钮组）每次点击 quick；Switch 正常时长（loading 中点击仍有波纹） | CLOSED | TestWaveControlTriggers + Wave 生命周期（C14）+ switch 真窗 spec |
| OPEN-22 | 性能 | Ticker 细通道（只标波纹节点脏，保层缓存）；探针加 Wave 动画帧 P95 | CLOSED | button-perf-100（≈1–3ms/帧） |

## 范围外（KNOWN，台账标注）

| ID | 差异 | 原因 |
|---|---|---|
| KNOWN-1 | ~~无 Wave 点击波纹~~ **R6 已实现**（Button/Checkbox/Radio/Radio.Button/Switch；见上） | — |
| KNOWN-2 | 无 hover/active 200ms 颜色过渡 | 跨组件现状（D11） |
| KNOWN-3 | 无 :focus-visible 焦点环（3px #91CAFF offset 1） | 全局 FocusRing token 未被任何组件消费（D11） |
| KNOWN-4 | 无 color×variant（14 预设色 + 5 变体矩阵） | 新 API，需主题调色板架构（D1） |
| KNOWN-5 | 无 Button.Group（legacy-group demo） | 新子组件（D1） |
| KNOWN-6 | 圆钮 50% 椭圆 vs 单一半径 | 宽>高时差异 <1px（D5） |
| KNOWN-7 | loading 图标出现/消失宽度过渡 | CSSMotion 中间动画不做，终态一致 |
| KNOWN-8 | href/htmlType/autoFocus | canvas 无锚点/表单语义，宿主职责 |
| KNOWN-9 | linear-gradient demo（ConfigProvider className） | 无 CSS className 机制，组件 API 之外 |

## 跨窗影响（本轮随行修复）

| 项 | 说明 |
|---|---|
| 文本锚（两字中文按钮） | 官方插空格后，alert（详情）/animation/app/badge/form/modal/anchor/drawer 的按钮文本锚更新为「提 交」等；alert 撤销为 text 变体保持紧凑（官方不插）；table 编辑为 link 变体不变 |
| 视觉 | 所有窗口按钮获得官方 2px 实心底边投影、large 圆角 8、两字中文官方间距；全窗审计回归验证 |