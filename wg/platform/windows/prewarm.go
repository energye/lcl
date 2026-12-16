package windows

import "errors"

// ErrTooLate 表示 Prewarm 在首个窗口创建之后才被调用。
//
// Windows 实测（R0）：线程一旦已有 IME 窗口，再激活 TSF 而不推入文档，
// 会让 CUAS 失效且无 TSF 接管——输入直通（输入法不可用）。Prewarm 因此
// 在检测到线程已有窗口时直接放弃，宁可不预热也不能破坏输入。
var ErrTooLate = errors.New("wg/platform/windows: prewarm must run before the first window")
