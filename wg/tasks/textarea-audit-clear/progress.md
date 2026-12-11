# textarea 审计 clear 进度

## 2026-12-11 · T0–T3 自校验 + A/B 回归

- `spec.go` Clear 分支重写：
  - `clearTarget`：clickPointIntoView 取稳定可注入点 → 点击 →
    焦点自校验（焦点为目标自身或后代）→ 未命中重试（3 次，含晚落帧
    二次判定）→ 耗尽显式失败「clear 未能聚焦目标」。
  - `sendClearKeys`：Ctrl+A / Delete 均发 Down+Up；发送后比较目标子树
    文本，未变化时重试一次（目标本已为空时 before==after 属正常态）。
  - 注释更正：carousel 轮 textarea 失败未复现、归因未证实；本自校验
    收敛“键序列静默丢给旧焦点”的失败类。
- A/B 机制回归 `clear_test.go::TestClearTargetTallTarget`：
  - 800×600 headless + Scroll 长页 + TextArea 600×900（目标中心 y=750
    初始在视口外）；
  - 旧路径（bounds 中心直接注入）后 `focusWithin=false`（A/B 前提成立）；
  - `clearTarget` 返回 true 且焦点落在目标子树；
  - `Ctrl+A/Delete` 后 `OnChanged` 收到空串（真正清空）。
- 真窗回归：`textarea --audit` failed=0（含全部 clear/paste 用例历史路径）；
  `input --audit` failed=0（clear 目标 input/input-password/input-menu 的
  焦点自校验不误报）。
- 探针 `textarea-audit-clear`：`go test ./wg/examples/internal/audit
  -run ^TestClearTargetTallTarget$`，covers spec.go + clear_test.go。
- 待 verify → 全量门禁 → close → 提交（与 carousel 勘误同轮）。

## 2026-12-11 · 门禁附带修复：Calendar 批量探针防抖

- 全量门禁 audits=110/110 全 PASS，但 §6A Calendar 批量探针
  best-of-3 单窗 4.1009ms > 4ms（与本轮改动无关）。
- standalone 复测 5 连：3.0/3.0/3.0/3.997/3.0ms，恰在 4ms 量化边界；
  判定为瞬时调度抖动，非系统性回归。
- 根修（防抖不放松预算）：批量探针 best-of-3 → best-of-5，阈值仍 4ms；
  修改 `wg/internal/gate/probes/calendar_test.go` 并复测。
