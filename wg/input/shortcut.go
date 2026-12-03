package input

import "reflect"

// 快捷键与意图（04-UI-INTERACTION.md §B8 落地）。
//
// 分层：
//   - Shortcuts 是**节点修饰**：挂在某子树根节点的 Handler 上，键从焦点
//     沿父链冒泡时匹配（命中即产生 Intent，按类型向上找 Action）；
//   - Actions 也是节点修饰：map[reflect.Type]IntentAction，按 Intent 动态类型查找；
//   - 应用级快捷键/动作注册在 Dispatcher 上，子树未消费时兜底。
//
// 消费顺序（C28/§B8）：焦点节点 Key 回调 → 父链 Key → 父链 Shortcuts →
// 应用级 Shortcuts → 未消费。文本输入（WM_CHAR）在按键链之后，由控件的
// Key 回调在"编辑键"分支里消化，不走本机制。

// Shortcut 是"修饰键 + 键码"的组合（修饰键与键码都精确匹配）。
type Shortcut struct {
	Mods Modifiers
	Code KeyCode
}

// Intent 是快捷键产生的意图，按动态类型路由到 IntentAction。
type Intent any

// ActionContext 是动作执行上下文。
type ActionContext struct {
	// Ev 是触发按键（诊断/条件判断用）。
	Ev *KeyEvent
	// Dispatch 是当前分发器（动作可继续查询/分发）。
	Dispatch *Dispatcher
}

// IntentAction 处理一个意图（Action 名已被语义动作枚举占用）。
type IntentAction func(ctx *ActionContext, in Intent)

// AppShortcut 注册应用级快捷键（子树未消费时兜底）。
func (d *Dispatcher) AppShortcut(s Shortcut, in Intent) {
	d.mu.Lock()
	if d.appShortcuts == nil {
		d.appShortcuts = map[Shortcut]Intent{}
	}
	d.appShortcuts[s] = in
	d.mu.Unlock()
}

// AppAction 注册应用级意图处理器（按意图的动态类型匹配）。
func (d *Dispatcher) AppAction(t reflect.Type, a IntentAction) {
	if t == nil || a == nil {
		return
	}
	d.mu.Lock()
	if d.appActions == nil {
		d.appActions = map[reflect.Type]IntentAction{}
	}
	d.appActions[t] = a
	d.mu.Unlock()
}

// matchShortcut 判断按键是否命中快捷键。
//
// 快捷键只匹配按下沿的无文本语义键：抬起不再触发（与编辑键"只在按下沿
// 执行"一致），可打印字符不参与（Ctrl 组合本身没有 Text）。
func matchShortcut(m map[Shortcut]Intent, ev *KeyEvent) (Intent, bool) {
	if len(m) == 0 || ev == nil || ev.Kind == KeyUp || ev.Text != "" {
		return nil, false
	}
	in, ok := m[Shortcut{Mods: ev.Mods, Code: ev.Code}]
	return in, ok
}

// runIntent 从命中节点向上查找 Action（含应用级）并执行。
func (d *Dispatcher) runIntent(ctx *ActionContext, chain []Handler, from int, in Intent) bool {
	t := reflect.TypeOf(in)
	if t == nil {
		return false
	}
	for i := from; i < len(chain); i++ {
		if a, ok := chain[i].Actions[t]; ok && a != nil {
			a(ctx, in)
			d.stats.Handled++
			return true
		}
	}
	d.mu.Lock()
	a := d.appActions[t]
	d.mu.Unlock()
	if a != nil {
		a(ctx, in)
		d.stats.Handled++
		return true
	}
	return false
}
