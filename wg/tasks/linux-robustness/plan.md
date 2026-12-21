# linux-robustness · 计划（2026-12-21）

> 用户要求：Linux 全功能代码健壮性检查；设计规范化；禁冗余/耦合；按功能
> 模块化解耦；提高可读性与可用性。先只读审计+方案评审，再分批重构。
>
> 审计全文：`docs/wg-engine/10-LINUX-ARCH-ROBUSTNESS.md`。

## 基线

- lcl `5053bc8`、docs `91e8b6f`；全量门禁 PASS tree=`58c220ad`
  （158 步、audits 110/110 含暗色 15/15）。
- 产物：`/tmp/wg/wg-input-final2` = final7，md5
  `2fa1a1db06d12b4369fc5fce848dc5f5`。
- 行为基线不可变：后续每批必须保持 110+15 审计、VM 矩阵、
  B860AV2.1-A2 实机表现不变。

## 分批（详见审计文档 §6）

1. **B1 协议纯化**：x11/wayland proto 纯编解码 + 表驱动单测；
   keysym/keycode 共享表；xtest 移出产品包。行为零变化。
2. **B2 生命周期**：Wayland 子对象 Destroy + conn.objs 清理；X11 FreeGC；
   Presenter 定时器取消；App 资源清理；连接丢失持久原因日志；泄漏测试。
3. **B3 IME 会话/健康/配置**：每窗 Host 对象替代 `tiHosts` 全局；
   `linux.Options` 单点 env；后端选择/健康/热切统一状态机；
   Stop 超时；daemon/Xwayland 重启矩阵。
4. **B4 CSD/输入/呈现状态机**：CSD `chrome.State`（活动/按钮/边缘/
   光标）单测；presenter chrome/candidates 拆分；两壳共享语义工具。
5. **B5 探针/测试硬化**：字符串探针→行为断言；`-race`（VM CGO）；
   泄漏/重启矩阵；文档同步。

每批：targeted tests + VM smoke → 全量门禁 → 单独提交。
B1+B2 可合并一次门禁；B3/B4 各自门禁；B5 收口。

## 验收

- 行为：110 浅+15 暗审计全绿；VM 矩阵（X11/Wayland selftest/
  clipboard/IME/resize/CSD）与 final7 一致；B860 实机复测通过。
- 结构：依赖规则脚本、env/全局状态 allowlist、Close 资源断言、
  产品包无验收工具。
- 健壮性：Xwayland/合成器/IME 杀重启矩阵；100 窗开关资源回基线；
  Stop 超时；`go vet` 零告警；VM `-race` 通过。
- 可读性：文件职责/行数预算；状态机有单测；公开 API 文档。

## 不做

- 不一次性重写；不改公共 platform 契约与像素/交互语义；
  不强行统一 X11/Wayland 协议实现；不引入新运行时依赖；GPU 不混入。