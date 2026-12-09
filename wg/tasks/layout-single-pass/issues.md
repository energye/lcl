# 布局协议单遍化 · 问题清单

> 编号 OPEN-*/CLOSED-*；语义边界先按 CSS/Flutter 裁定写入 plan 语义矩阵。

- CLOSED-01（T3 裁定，T5 oracle 修订）：fillWidth 定宽语义——宽确定
  （紧约束/fixedW）→ 单遍钉紧；宽不定（auto/shrink-to-fit 父）→ 先按
  auto 参与内容测量，父终宽落定后按 width:100% **补钉一次**（CSS 百分比
  对已定包含块宽度；有界第二段 ≤2 次/子，沿链一次级联）。T5 A/B 交互
  oracle 实证：不补钉会让 Width<=0 日历等填充兜底链内部塌成 0 宽（可见
  回归）；补钉后交互帧逐字节 diff=0。锁定：TestSemFillWidthShrinkParentPin /
  TestSemFillWidthNestedPin。
- CLOSED-02（T3 裁定）：纵向 auto 高容器内 flex 权重子 share=0（与旧
  place 结果一致；主轴不定 → free=0）。锁定：`TestSemFlexVerticalShareZero`。
- CLOSED-03（T2 实现 + T3 锁定）：Wrap 换行需子自然宽，允许 desired 内
  一次 max-content 测量；定位按最终主轴宽重建分行、不重排。锁定：
  `TestSemWrapFillWidthChild`、`TestWrapTextNaturalWidth`。
- CLOSED-04（T4 收口）：Scroll 内容/视口约束一次给全（layoutScrollSingle），
  `SetScrollOffset` 路径改**纯定位**（不再调用子 Layout，高频滚轮零布局
  计算；量程用 contentExtent 即时刷新，固定尺寸增长立即钳制）。滚动帧/
  固定层（Affix）/blit 契约保持：blit 逐像素等价×3 组、widgets Scroll/Affix
  组、diag --hit/--layers 矩阵全绿。锁定：`TestSemScrollPlacePurePosition`、
  `TestSemScrollSinglePassCounts`、`TestSemScrollUnboundedAxisFresh`。
- CLOSED-05（T3 裁定，T5 修订）：maxW 钳制的 auto 父级内 fillWidth 子按
  **钳后终宽**补钉（CSS 语义，同旧行为）。锁定：`TestSemFillWidthMaxClampPin`。
- CLOSED-06（T3 裁定）：交叉轴不定时 CrossStretch 子不拉伸（自然交叉）；
  交叉确定时一次 tight 拉伸且显式交叉尺寸不拉伸。锁定：
  `TestSemCrossStretchAutoNatural` / `TestSemCrossStretchDetermined`。
- CLOSED-07（T2 实现 + T3 锁定）：Scroll 视口轴无界时按**本帧**内容定
  视口（弃跨帧陈旧 contentSize）；视口定宽优先于无界入约束。锁定：
  `TestSemScrollUnboundedAxisFresh`。
- CLOSED-08（T2 实现 + T3 锁定）：Grid 行高拉伸保留"测量 → tight 行高"
  两段（CSS grid 同为 intrinsic+layout 分段）。宽确定 ≤2 次/格；宽无界
  3 次（Unbounded 测内容定 cellW → 重测 → 拉伸），与旧协议同数、不随
  嵌套放大；全局预算 computes ≤2×nodes。锁定：`TestSemGridRowStretch`。
- CLOSED-09（T2 实现，T5 修订）：Wrap 内 fillWidth 子——宽确定一次钉；
  宽不定先 auto 测量，按**最终行宽**补钉并重建分行（旧 placeWrap 语义；
  ≤2 次）。锁定：`TestSemWrapFillWidthChild`。
- OPEN-10（T2 语义清理，T5 oracle 确认）：① 横向 Flex + CrossStretch 下
  fillWidth 子保留钉宽（旧 place ⑤ 重排会丢钉宽）；② Scroll 无界轴用
  本帧内容。均由 A/B 逐窗与交互 oracle 确认 diff=0（T5 结果见 progress）。
- OPEN-12（T5 定稿）：place 收敛段的成本边界——shrink-to-fit 系链（最终
  约束与预测约束不一致处）按旧成本补排（≤旧协议，不放大），可预判链
  （fill/权重/拉伸/Scroll）保持 1×。像素平价以 A/B 逐字节 diff=0 为硬
  门禁；性能以 stress/Calendar 探针与 doc 页实测毫秒级为准。
- CLOSED-13（T9 门禁暴露并修复）：文本掩版生命周期缺陷——DWrite 的
  IDWriteGlyphRunAnalysis 在 CreateAlphaTexture 时惰性读取创建时的
  glyphRun 数据，run 数组若在已返回的函数栈上则可能被复用，导致同字形
  栅格化 bounds/相位偶发漂移（Roboto 探针字体 ~3%/渲染 复现）。修复：
  glyphMaskStage 合并建分析/取 bounds/取纹理并在其后 runtime.KeepAlive
  保活 run 缓冲；修复后 400 对 0 抖动、text-engine 探针稳定通过。
  覆盖：text-engine 探针 covers 已登记 provider_windows.go。
- CLOSED-11（T2 实现 + T3 锁定）：Box 定位子参与内容测量（Stack 跳过）；
  keepSize=false 在自身尺寸算定后一次 tight 铺满、keepSize=true 保持自身
  尺寸。锁定：`TestSemBoxIncludesPositioned`。
