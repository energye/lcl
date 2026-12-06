# Alert 已知问题登记

> 状态：A0 基线，无 OPEN 项。

## OPEN

（实现期间新增）

## 已关闭

（无）

## 已关闭（本轮）

- ~~ALERT-FLEX-HEIGHT~~：横向 Flex 自然高度不计 flex 子项，内容列
  flex:1 时根高被算成 16/64（RED 实测）。修复：预测量图标/action/关闭
  自然宽 → contentW 固定排版（Scroll.buildBoth 同款），内容列改非 flex。
- ~~ALERT-CLOSE-FRAME~~：headless 手动泵下动画帧数不足（探针误判）。
  修复：预算按有效动画帧计，并保留 afterClose/卸载终态断言。
- ~~ALERT-ANIM-REBUILD~~：关闭动画每帧 MarkDirty 整页重建，100 实例
  负载下 P95 16.9ms 超 §6A 16ms。修复：动画期原地改节点（高度/内距/
  透明度 + RequestFrame），结束才重建落 0 高；连关 3 条取样 21 帧，
  P95 11–12ms。
