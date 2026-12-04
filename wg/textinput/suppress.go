package textinput

import "unicode/utf16"

// SuppressQueue 记录"已由后端自行写入"的提交结果 UTF-16 码元序列，
// 供宿主吞掉系统随后补发的同名 WM_CHAR（部分 TIP 在 TSF 文本存储提交后
// 仍会补发字符；不吞会重复上屏）。按序匹配，任何不匹配立即作废，
// 新按键到达时清空（ClearSuppressed），避免误吞后续真实输入。
type SuppressQueue struct {
	units []uint16
}

// Arm 用提交结果布置抑制队列（空串忽略）。
func (q *SuppressQueue) Arm(result string) {
	if result == "" {
		q.units = q.units[:0]
		return
	}
	q.units = utf16.Encode([]rune(result))
}

// Take 尝试消费一个 WM_CHAR 码元；匹配队首返回 true。
func (q *SuppressQueue) Take(code uint16) bool {
	if len(q.units) == 0 {
		return false
	}
	if q.units[0] != code {
		q.units = q.units[:0]
		return false
	}
	q.units = q.units[1:]
	return true
}

// Clear 清空队列（新按键/新组合）。
func (q *SuppressQueue) Clear() { q.units = q.units[:0] }

// Len 返回剩余待吞码元数（诊断/测试）。
func (q *SuppressQueue) Len() int { return len(q.units) }
