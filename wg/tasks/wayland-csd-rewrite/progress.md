# wayland-csd-rewrite · 进度（2026-12-18）

## 状态

- SPEC_RED：用户反馈已导入（完整清单拍板）。
- 已实现（平台 CSD 状态机重写，仍保持平台层单一呈现路径）：
  - xdg_toplevel 状态全量解析：maximized/fullscreen/activated/tiled。
  - 活动/非活动标题条：`wl_keyboard enter/leave` 驱动，非活动灰化。
  - 按钮状态机：hover/pressed 背景、释放仅在同一按钮内生效、移出取消；
    字形改系统字体矢量（─/□/▣/×），字体缺失回退线条图标。
  - 四角 12px、四边 8px resize 命中；右键标题栏
    `xdg_toplevel.show_window_menu`。
  - 标题系统字体抗锯齿（已有）保留；主题底色跟随。
- 探针：`wayland-csd-rewrite` PASS（交叉编译 + 状态/字形/窗口菜单护栏）。

## 未完成（如实标注，继续下一迭代）

- [ ] ARGB surface 圆角/阴影（需 alpha 呈现 + input/opaque region）。
- [ ] HiDPI/分数缩放（buffer_scale/viewporter）。
- [ ] F10/菜单键键盘可达性与 Tab 聚焦按钮。
- [ ] 与 gedit 并排像素级 12 项验收矩阵。

## VM 证据

- `csd1.png`：标题栏系统字体、右侧矢量字形按钮（− □ ×）可见。

## 2026-12-19 输入整体回归收敛（补充）

- `inputButton` 候选面板命中提前到 `csd==0` 分支之前：SSD（sway
  server_side）路径点击候选不再透传到编辑器；释放只消费 candPressed。
- 禁用页箭头不再命中（presenter candPrevOK/candNextOK）。
- 回归：VM Wayland CSD/候选、X11 壳输入均 PASS；详见 docs/08 §13.7。
