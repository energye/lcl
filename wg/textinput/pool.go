package textinput

import "sync"

// Pool 按 UI 线程共享输入服务（任务契约：每 UI 线程一个服务、每窗口一个会话）。
//
// 用法：进程内保留一个 Pool；宿主在窗口接入时用 UI 线程标识 Acquire，
// 窗口注销时 Release。首个 Acquire 创建并 Start 服务，最后一个 Release
// 执行 Shutdown（平台销毁顺序由 Method 内部保证）。
//
// 同一线程再次 Acquire 会复用已有服务（method 参数被忽略）——平台后端
// 必须线程级唯一（TSF 线程管理器按线程单例）。
type Pool struct {
	mu      sync.Mutex
	entries map[uintptr]*poolEntry
}

type poolEntry struct {
	svc  *Service
	refs int
}

// Acquire 取得线程对应的服务（首次创建并 Start）。
func (p *Pool) Acquire(threadID uintptr, h Host, m Method) (*Service, error) {
	p.mu.Lock()
	if p.entries == nil {
		p.entries = map[uintptr]*poolEntry{}
	}
	if e := p.entries[threadID]; e != nil {
		e.refs++
		p.mu.Unlock()
		return e.svc, nil
	}
	svc := NewService(h, m)
	p.entries[threadID] = &poolEntry{svc: svc, refs: 1}
	p.mu.Unlock()
	if err := svc.Start(); err != nil {
		p.mu.Lock()
		delete(p.entries, threadID)
		p.mu.Unlock()
		return nil, err
	}
	return svc, nil
}

// Release 归还线程服务引用；最后一个引用归还时 Shutdown。
//
// 调用方必须先 Detach 自己的窗口会话（Service.Detach）。
func (p *Pool) Release(threadID uintptr) {
	p.mu.Lock()
	e := p.entries[threadID]
	if e == nil {
		p.mu.Unlock()
		return
	}
	e.refs--
	if e.refs > 0 {
		p.mu.Unlock()
		return
	}
	delete(p.entries, threadID)
	p.mu.Unlock()
	e.svc.Shutdown()
}
