# 动画粗通道通查与迁移（Ticker 节点级）· 进度

## 2026-09 · 背景与归属

- 来源：button 示例窗 10.5% CPU 反馈（任务 button-loading-cpu）。定位为
  引擎 animLegacy 粗通道（每帧整窗标脏 + 关层缓存），并确认同类问题不止
  Button：Skeleton 呼吸、Spin 圆环、Icon{Spin} 家族均属同一机制或漏驱。
- 本任务：全部稳态/过渡动画统一迁移 **Ticker 节点级通道**（Wave 同款），
  粗通道只保留旧宿主兜底与窗口级显式声明（multi-window demo）。

## 2026-12-09 · 通查清单与迁移（T0–T2 完成）

### 清单（全量 grep：ctx.SetAnimating / time.Since 渲染闭包）

| 组件/位置 | 原机制 | 处置 |
|---|---|---|
| Button loading（button.go） | SetAnimatingClaim 整窗 | 已迁移：改为 **Icon 自持** Ticker（见下） |
| Icon{Spin}（icon.go） | 无驱动（只有 Button 宿主推动） | **自持 Ticker**（任何宿主/独立示例都真旋转；Switch loading/图标示例由"假静态"转为真动画——antd 语义补全） |
| widgets.Spin（display.go） | SetAnimatingClaim 整窗 | Ticker 节点级（环矩形伤害） |
| Skeleton.Animated（display.go） | SetAnimatingClaim 整窗 | Ticker 节点级（呼吸条集合；伤害=骨架包围盒） |
| Skeleton.Button / Input / Image | 无驱动（静态漏动画） | 自持 Ticker（同上） |
| Anchor 点击平滑滚动（anchor.go） | SetAnimatingClaim 整窗 | Ticker(a) 逐帧 ScrollTo（滚动视口自身伤害；落终值注销）；`tickFrame` 新增 |
| nav 指示条 | 已为 Ticker | 不动（注释勘误） |
| multi-window demo | 窗口级显式 SetAnimating | 保留（设计语义：动态组件窗） |

- 公共设施：`wg/widgets/anim.go` 的 nodeTicker/nodeTickerOff——逐帧只标指定
  节点脏（`ClipRectInRoot` 空即跳过：滚出视口零标脏零呈现）；旧宿主
  （Ticker=nil）退回 SetAnimating 兜底；owner 按唯一身份去重（本次还修了
  Button 曾用 b 作 owner 顶掉 Wave ticker 的连带 bug）。

### 数值（真窗 1920×1080 最大化，8 核机器；旧/新为 2942114 与新树同机对测）

| 窗口 | 修复前 | 修复后 |
|---|---|---|
| button（loading 按钮在折叠下方） | 10.5% | **0.1%** |
| spin | 9.45% | **2.17%** |
| skeleton | 10.74% | **2.49%** |
| icon（原"假静态"→真旋转） | 0%（未动画） | 2.98%（语义补全） |
| switch（loading 旋钮同上） | 0%（未动画） | 1.49%（语义补全） |
| anchor（空闲） | 0% | 0%（平滑滚动仅点击期，且视口级伤害） |

- 动画帧伤害（headless 探针）：skeleton 13068px²（≤包围盒 1.5×）、
  skeleton-button 1716、spin 900、icon 484、Button loading 256；滚出视口
  10 tick 帧 0 呈现。
- **残差定性（OPEN-01）**：修复后 ~1.5–3% 来自 `composite.Build` 每脏帧
  整树回放（~1500 节点 doc 页 ≈3ms/帧 @60Hz，与动画面积无关）。这是既有
  "重建模型"引擎专项（feedback-wg-layer-cache-boundary），不在本组件轮；
  单独立项建议：层树/子树录制复用（动画帧只重录脏子树）。

### 回归

- `go test ./wg/scene ./wg/widgets ./wg` 全绿（Wave 生命周期、Skeleton/
  Switch/Anchor/Icon/Spin 既有用例）。
- 真窗审计：button 12 页/switch 1/spin 1/icon 1/skeleton 4/anchor 10 全部
  failed=0。switch 审计语义升级：disabled-no-op 模板支持 `of` 排除
  自驱动动画子树（旋转旋钮属合法逐帧变化，其余区域仍须零变化）；
  `wg/examples/switch/spec.json` loading 用例已标注。
- 探针 `anim-scope-sweep`（gateprobe）：四组件动画帧伤害≤包围盒 1.5× +
  滚出视口零呈现 + Button loading 双场景；阈值写死。

- 下一步 T3（待授权）：全量门禁（verify/run/close）+ lcl/docs 提交。
