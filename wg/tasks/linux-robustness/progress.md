# linux-robustness · 进度（2026-12-21）

## 状态：只读审计完成，待方案评审（未改功能代码）

## 已完成的审计证据

- 范围：`platform/x11`、`platform/wayland`、`platform/linux`、
  `platform/freetype`，共 40 个 Go 文件 / 约 19.6k 行。
- 方法：`GOOS=linux go list` 依赖图、`GOOS=linux go vet`、包级变量/
  env/goroutine/timer/`_ =` 全量盘点、最近故障复盘（sync/CSD/IME/
  resize/audit）。
- 关键发现（全文见 `docs/wg-engine/10-LINUX-ARCH-ROBUSTNESS.md`）：
  - S1：Wayland 子对象（xdg_surface/toplevel/fractional/viewport）无
    Destroy、`conn.objs` 不摘除；X11 GC 不释放；App 级 cursor/clipboard
    资源无清理入口；X11 连接丢失无持久原因。
  - S2：进程级 `tiHosts`/`tiPool`/`platformIM`；31 处生产 env 读取
    （init 读取的 trace/通道开关不可按实例注入）；IME 通道选择在
    wayland shell / ime_proxy / fcitx / ibus 重复；CSD 光标/按钮状态分在
    Window/Presenter/csd 三层；Presenter 定时器不可取消且 Close 后可能
    回调。
  - S3：keysymCode/xkbKeycodeOffset 两壳重复；xtest 验收代码在产品包；
    15 个 Linux 探针约 106 处 `strings.Contains`（本轮已因字符串改动
    误挂两只探针）。
  - S1：`dbus.errorMessage` 固定偏移 unsafe（`go vet` 告警
    `possible misuse of unsafe.Pointer`，dbus.go:135）。
  - S2：IME `Stop` 的 `workerWG.Wait()` 无上界；daemon/Xwayland 重启后
    无统一健康状态与重建路径（X11 候选失联事故）。

## 产出

- 审计+方案：`docs/wg-engine/10-LINUX-ARCH-ROBUSTNESS.md`
- 计划：`wg/tasks/linux-robustness/plan.md`
- 任务：`wg/tasks/linux-robustness/task.json`（NEW）

## 下一步（待用户拍板）

1. 评审审计文档与 B1–B5 分批顺序；
2. 确认 B1 起动的第一批范围（协议纯化）与是否合并 B1+B2 一次门禁；
3. 按批实施：每批 targeted tests + VM smoke + 全量门禁 + 单独提交。
## 2026-12-21 B1 实施（协议纯化，行为零变化）

- X11：`platform/x11/proto` 纯解码层（Event 布局 + `SyncRequestCounter`），
  `wire.go` 用类型别名/薄封装接线，`shell_linux.go` sync 分支走纯解码；
  表驱动单测覆盖 ClientMessage/sync（WM_PROTOCOLS+data[2..3]）/
  Configure/PropertyNotify/按键 detail。
- Wayland：`platform/wayland/proto` 核心 opcode 常量表（display/registry/
  compositor/surface/callback/shm/seat/pointer/xdg），`wl.go`/`wire.go`
  全部核心调用改用常量；表驱动测试锁定声明序。
- keysym：新增 `platform/linux/keymap` 共享功能键表；X11 保留数字键盘
  局部扩展、Wayland 保留字母扩表，行为与 final7 一致。
- 探针：注册 `linux-robustness-proto`（纯表单测 + Linux 交叉编译 +
  架构护栏），单跑 PASS。
- VM smoke：B1 产物 X11/Wayland `selftest` 均 EXIT=0，
  clipOK/multiOK=true（/tmp/wg/wg-input-b1 md5
  `170544e5debf02c7d3d5f03b7d36d073`）。
- 延期：xtest/虚拟输入移出产品包需先引入 Conn 原始请求 API，并入 B2
  生命周期批次处理（避免为搬文件扩大产品接口）。
