# wayland-shell-freeze · 进度（2026-12-18）

## 状态

- SPEC_RED：用户反馈已导入。
- 实现完成（异步传输层重写）：
  - `platform/linux/ibus`、`platform/linux/fcitx` 全部 D-Bus 调用迁移到
    专属 worker（`async.go`）：UI 线程只投递命令，永不等待 D-Bus。
  - 按键语义对齐 GTK：IME 聚焦时乐观消费，`ProcessKeyEvent` 异步；
    未消费键经 `HostKeyForwarder` 原样回送键链。
  - 组合/提交/删除信号经 `HostUIA.RunOnUI` 切回 UI 线程。
  - 重连/CreateInputContext/ListEngines 等均 worker 化；地址过滤
    `fcitx_random_string`（fcitx5 伪造 IBus 地址）。
  - Wayland 读/呈现等待保留；后续 T5 继续（presenter busy 非阻塞）。
- 探针：`wayland-shell-freeze`（交叉编译 + 异步护栏）PASS。

## VM 证据（GNOME Wayland）

- 中文输入：默认会话 `a` 直通；Shift+`nihao` → preedit `ni hao` +
  候选 `1.你好 2.你号…`；按键耗时 1–45ms。
- daemon 挂起（SIGSTOP 58317）期间注入 10 次指针移动：
  日志行数 5539→6029（事件循环持续处理，窗口未冻结）；daemon 恢复后
  下一键 1.8ms 正常插入（自愈）。
- live 探针：engines=889，trigger libpinyin→xkb:us::eng→libpinyin PASS。

## 剩余

- [ ] T5 presenter busy 非阻塞化（下一迭代）。
- [ ] T7 全场景 20 轮压测（门禁前完成）。

## 2026-12-19 输入整体回归收敛（补充）

- 恢复异步重写丢掉的 `ForwardKey/ForwardKeyEvent` 回送：匹配在途键后送
  回键链（fcitx/IBus）；队列满或 worker 关闭时 FilterKey 直接 ForwardKey，
  不吞键；`workerWG.Add` 移入启动锁内。
- fcitx `UpdateClientSideUI` 改 `RunOnUI` 投递（worker 不再直接改 UI），
  补 len/焦点守卫；Detach 异步 DestroyIC；daemon/总线断连 dropConn 重建。
- 回归：宿主单测、VM wl3/ibus3/fcitx3、双后端 live、Wayland/X11 真窗
  preedit/候选/commit 全 PASS；详见 docs/08 §13.7、coverage 第 216 轮。
