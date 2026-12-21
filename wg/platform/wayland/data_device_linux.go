//go:build linux

package wayland

// wl_data_device_manager：剪贴板（CLIPBOARD）文本传输。
//
// 协议对象：wl_data_device_manager → wl_data_device（每 seat 一个）、
// wl_data_source（写）、wl_data_offer（读）。文本经 pipe fd 流式
// （send/receive），无大小上限；MIME 协商按 GTK3/Qt5 顺序：
// text/plain;charset=utf-8 > UTF8_STRING > text/plain > TEXT > STRING。
//
// 线程：Conn 属 UI 线程，Clipboard 读写与 X11 壳同语义（非 UI 线程经
// InvokeSync 转发，避免跨线程协议请求）。

import (
	"errors"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/energye/lcl/wg/input"
)

// DataDeviceManager 是 wl_data_device_manager。
type DataDeviceManager struct{ Object }

// NewDataDeviceManager 绑定 wl_data_device_manager（v3）。
func (r *Registry) NewDataDeviceManager(g RegistryGlobal) *DataDeviceManager {
	m := &DataDeviceManager{}
	m.id = r.bind(g, 3, m)
	m.conn = r.conn
	return m
}

// CreateDataSource 创建写端数据源。
func (m *DataDeviceManager) CreateDataSource() *DataSource {
	ds := &DataSource{}
	ds.conn, ds.id = m.conn, m.conn.NewID()
	m.conn.register(ds.id, ds)
	m.conn.newMsg(m.id, 0).u32(ds.id).Send()
	return ds
}

// GetDataDevice 创建 seat 的数据设备。
func (m *DataDeviceManager) GetDataDevice(seat *Seat) *DataDevice {
	dd := &DataDevice{}
	dd.conn, dd.id = m.conn, m.conn.NewID()
	m.conn.register(dd.id, dd)
	m.conn.newMsg(m.id, 1).u32(dd.id).u32(seat.ID()).Send()
	return dd
}

// DataSource 是 wl_data_source（写剪贴板）。
type DataSource struct {
	Object
	cb *Clipboard
}

func (s *DataSource) Offer(mime string) *DataSource {
	s.conn.newMsg(s.id, 0).str(mime).Send()
	return s
}

func (s *DataSource) Destroy() {
	s.conn.newMsg(s.id, 1).Send()
	s.conn.objs[s.id] = nil
}

func (s *DataSource) handle(m *Msg) {
	switch m.Op {
	case 1: // send(mime, fd)
		m.Str() // mime：我们只提供文本，直接写全部
		fd, _ := m.FD()
		if fd >= 0 {
			s.writeText(fd)
		}
	case 2: // cancelled
		if s.cb != nil {
			s.cb.mu.Lock()
			if s.cb.source == s {
				s.cb.owned = false
			}
			s.cb.mu.Unlock()
		}
	}
}

func (s *DataSource) writeText(fd int) {
	f := os.NewFile(uintptr(fd), "wl-send")
	defer f.Close()
	if s.cb == nil {
		return
	}
	s.cb.mu.Lock()
	text := []byte(s.cb.text)
	s.cb.mu.Unlock()
	_, _ = f.Write(text)
}

// DataOffer 是 wl_data_offer（读剪贴板）。
type DataOffer struct {
	Object
	mimes map[string]bool
}

func (o *DataOffer) Receive(mime string, fd int) {
	o.conn.newMsg(o.id, 1).str(mime).fd(fd).Send()
}

func (o *DataOffer) Destroy() {
	o.conn.newMsg(o.id, 2).Send()
	o.conn.objs[o.id] = nil
}

func (o *DataOffer) handle(m *Msg) {
	if m.Op == 0 { // offer(mime)
		if o.mimes == nil {
			o.mimes = map[string]bool{}
		}
		o.mimes[m.Str()] = true
	}
}

// DataDevice 是 wl_data_device。
type DataDevice struct {
	Object
	app      *App
	offers   map[uint32]*DataOffer
	current  *DataOffer
	hasOffer bool
}

func (d *DataDevice) SetSelection(source *DataSource, serial uint32) {
	tracef("data_device: set_selection serial=%d source=%v", serial, source != nil)
	// 协议参数序：source(object, 可空) 在前，serial 在后。
	m := d.conn.newMsg(d.id, 1)
	if source != nil {
		m.u32(source.id)
	} else {
		m.u32(0)
	}
	m.u32(serial).Send()
}

func (d *DataDevice) handle(m *Msg) {
	switch m.Op {
	case 0: // data_offer(new_id)
		id := m.U32()
		o := &DataOffer{mimes: map[string]bool{}}
		o.conn, o.id = d.conn, id
		d.conn.register(id, o)
		if d.offers == nil {
			d.offers = map[uint32]*DataOffer{}
		}
		d.offers[id] = o
	case 5: // selection(offer)
		id := m.U32()
		if d.current != nil {
			d.current.Destroy()
			delete(d.offers, d.current.id)
		}
		if id == 0 {
			d.current = nil
			d.hasOffer = false
			return
		}
		o := d.offers[id]
		if o == nil {
			o = &DataOffer{mimes: map[string]bool{}}
			o.conn, o.id = d.conn, id
			d.conn.register(id, o)
		}
		d.current = o
		d.hasOffer = true
	}
}

// Clipboard 实现 input.Clipboard（Wayland CLIPBOARD 文本）。
type Clipboard struct {
	app *App

	mu     sync.Mutex
	text   string
	owned  bool
	source *DataSource
}

func newClipboard(a *App) *Clipboard { return &Clipboard{app: a} }

func (c *Clipboard) onUIThread() bool {
	if c.app == nil || c.app.conn == nil {
		return false
	}
	return CurrentThreadID() == c.app.uiTID
}

// mimePref 是文本 MIME 优先级（GTK/Qt 同集）。
var mimePref = []string{
	"text/plain;charset=utf-8",
	"UTF8_STRING",
	"text/plain",
	"TEXT",
	"STRING",
}

// ReadText 读取合成器剪贴板文本。
func (c *Clipboard) ReadText() (string, bool) {
	if !c.onUIThread() {
		var (
			s  string
			ok bool
		)
		if c.app != nil && c.app.anyWindow() != nil {
			c.app.anyWindow().InvokeSync(func() { s, ok = c.ReadText() })
		}
		return s, ok
	}
	c.mu.Lock()
	owned, text := c.owned, c.text
	c.mu.Unlock()
	if owned {
		return text, text != ""
	}
	d := c.app.dataDev
	if d == nil || !d.hasOffer || d.current == nil || len(d.current.mimes) == 0 {
		return "", false
	}
	mime := ""
	for _, m := range mimePref {
		if d.current.mimes[m] {
			mime = m
			break
		}
	}
	if mime == "" {
		return "", false
	}
	// pipe：receive 端给合成器/源应用，读端带超时防源应用失联。
	var p [2]int
	if err := syscall.Pipe2(p[:], syscall.O_CLOEXEC|syscall.O_NONBLOCK); err != nil {
		return "", false
	}
	rf := os.NewFile(uintptr(p[0]), "wl-recv-r")
	wf := os.NewFile(uintptr(p[1]), "wl-recv-w")
	defer rf.Close()
	d.current.Receive(mime, p[1])
	wf.Close() // 请求已带走 wfd 的副本，关闭本地写端让 EOF 可达
	_ = rf.SetReadDeadline(time.Now().Add(600 * time.Millisecond))
	var buf []byte
	tmp := make([]byte, 64*1024)
	for {
		n, err := rf.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			if len(buf) > maxClipboard {
				return "", false
			}
		}
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return "", false
			}
			break // EOF
		}
	}
	s := strings.TrimRight(string(buf), "\x00")
	return s, s != ""
}

const maxClipboard = 64 << 20

// WriteText 写合成器剪贴板（需要最近一次输入 serial）。
func (c *Clipboard) WriteText(text string) {
	if !c.onUIThread() {
		if c.app != nil && c.app.anyWindow() != nil {
			c.app.anyWindow().InvokeSync(func() { c.WriteText(text) })
		}
		return
	}
	d := c.app.dataDev
	if d == nil || c.app.dataMgr == nil {
		return
	}
	c.mu.Lock()
	old := c.source
	src := c.app.dataMgr.CreateDataSource()
	src.cb = c
	c.source = src
	c.text, c.owned = text, true
	c.mu.Unlock()
	for _, m := range mimePref {
		src.Offer(m)
	}
	d.SetSelection(src, c.app.lastSerial)
	if old != nil {
		old.Destroy()
	}
	_ = c.app.conn.Sync()
}

// onSelectionClear 本地状态复位（合成器已换选择）。
func (c *Clipboard) onSelectionClear() {
	c.mu.Lock()
	c.owned = false
	c.mu.Unlock()
}

// 编译期断言。
var _ input.Clipboard = (*Clipboard)(nil)
