# Card 对齐进度

## 2026-12-10 · 审计（T0）

- 官方源码：`components/card/{Card.tsx,Meta.tsx,Grid.tsx,index.tsx}`、
  `style/index.ts` + 11 个 demo 全量精读。
- 官方 UMD 实测（antd@5.29.3 + React18 + dayjs，reset.css，本地 file://）：
  - 默认卡 300×213：border 1px `#F0F0F0`、radius 8、无阴影、padding 0；
    head h=56（padding 0 24、border-bottom 1px #F0F0F0、margin-bottom −1、字
    16/25.14/600）、title x=25、正文 padding 24（内容顶=80.08）、
    actions 47（li margin 12 0 + 行盒 22、li 宽 298/3=99.33、项间竖线 1px 高 22、
    span 14/22 cursor pointer hover #1677FF）；
  - 无边框 variant：无 border + 三层 boxShadowTertiary（0 1px 2px .03 /
    0 1px 6px -1px .02 / 0 2px 4px .02），头内距 0 24、正文 x=24；
  - cover：有头 y=56（头 −1 互叠）、无头 y=0；margin `-1px -1px 0`、
    宽=卡片外宽（左右出血）；
  - small 头 38/内距 12；inner 头底 rgba(0,0,0,.02)/正文 16 24；
    loading 正文换 Skeleton(4 行)保留 actions；tabs 头 97.14；
  - getDesignToken：colorBorderSecondary `#F0F0F0`（=wg Split）、
    colorTextHeading .88（=wg Text）、colorTextDescription .45（=.TextDescription）。
- 现状基线：`TestCard*` 旧结构全绿；`--audit` pages=4 failed=0（3 段浅断言）。
- 差异 12 项 → 任务映射（plan.md §0）；决策 D1–D12 冻结。

## T1–T6 实现（2026-12-10）

- `display.go` Card 重写：分段 `head → cover → body → actions`；外层 padding=1
  （描边 border-box 让位）；头 55 行（min）+ 1 线 = 56、行内距 0 24、垂直居中、
  margin-bottom −1；正文默认 24；actions 满宽 bg Surface + 底角 8 + 顶线 +
  行 min 46、FlexTight 等分、项间 1×22 竖线、Box Center、Pointer；cover
  左右出血 −1（无头含顶部 −1）；Elevated=无描边+Elevation[0] 阴影；
  NewCard 默认 outlined（取消默认阴影）。
- `basic.go` Label 增 `Weight text.Weight`（零值=Normal；demo 卡头 16/SemiBold）。
- 示例重写 6 demo（三段式 300 / actions 300 / cover 240 / 无边框 300 /
  简单 300 / 多列行 900 三等分），官方不支持形态不建卡（台账标注）。
- spec 重写：6 段 26 用例（头高/缩进/正文顶/描边色/线色/actions 高与等分与
  竖线/项居中/cover 出血与 y/头像灰比/无边框/简单卡/多列等宽间距同顶线），
  apiRows=8。
- 像素回归 `card_visual_test.go`：描边行 #F0F0F0 实色 1px、圆角外透页背景、
  头/actions 通栏线近色扫描（±8 容忍分数坐标 AA）、borderless 顶缘 Surface +
  边缘外阴影压暗。
- §6A 探针 `TestProbeCard100`（100 混合卡）：mount 21.9ms、稳态 P95 0ms、
  失效重绘 best 17.5ms（all 17.9/17.5/18.0ms）——阈值 250/16/30ms 全达。

## 聚焦回归（2026-12-10）

- `go test ./wg/widgets -run 'TestCard'`：全绿（度量 + 像素）。
- `go test ./wg/widgets ./wg ./wg/examples/doc ./wg/examples/internal/audit`：全绿。
- `go build ./wg/... && go vet ./wg/... && checkdeps`：OK。
- `go test ./wg/examples/gates`：全窗 headless 自检全绿（275.97s）。
- `go run ./wg/examples/card --audit`：**failed=0**（33 findings 全 PASS；
  droppedInput=164 为页面加长后滚轮触底丢弃，非失败）。
  关键值：头高 56、标题 x 锚 Δ0（25）、正文 y Δ0（80）、描边实测 #F0F0F0、
  actions 高 47/项宽 99/竖线 ×2/项居中 Δ0、cover 240×120 y Δ0（56）、
  borderless 正文 y Δ0（79）、简单卡 y Δ0（25）、多列宽 289/间距 16.0/同顶 Δ0。
- 演示收尾：actions 文字色改为 `TextDescription`（.45，官方 li 色；
  样式仍由操作项组件自带）。

## 停点：用户真窗复验通过（2026-12-10）

- `go run ./wg/examples/card` 对照官方支持形态：三段式/actions/cover/
  无边框/简单/多列——复验通过（用户「通过」）。

## T8/T9 全量门禁与收口（2026-12-10）

- `wg-gate task verify`：VERIFIED，tree `63289c50`（探针 PASS，4.4s）。
- `wg-gate run`：**PASS**，tree `f5b03d0f`，**204 步全 PASS、audits=110/110**、
  diag 全矩阵、§6A 探针、四目标交叉编译（linux-amd64/darwin-arm64/
  android-arm64/ios-arm64）全过，0 FAIL/0 TIMEOUT。
- `wg-gate task close`：**CLOSED**（gateReport `report-f5b03d0f...json`，
  verifiedTree `63289c50`，probeReport PASS）。
- 待提交（停点）：lcl 本轮文件已暂存；docs 仓 parity/coverage/card.md 待随
  本轮一并提交（需提交授权，不 push）。
