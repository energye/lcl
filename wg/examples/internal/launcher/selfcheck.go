package launcher

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/energye/lcl/wg"
	"github.com/energye/lcl/wg/examples/doc"
	"github.com/energye/lcl/wg/scene"
)

// dumpBacking 按 WG_DUMP_BACKING=<path> 把首帧合成缓冲写成裸像素文件
// （8 字节头 W/H 小端 + RGBA 行序），供 A/B 布局等价 oracle 逐字节比较。
// stdout 保持纯 JSON 供门禁解析；未设环境变量时零开销。
func dumpBacking(id string, c *wg.Container) {
	path := os.Getenv("WG_DUMP_BACKING")
	if path == "" {
		return
	}
	b := c.Backing()
	if b == nil {
		fmt.Fprintf(os.Stderr, "[dump-backing] id=%s 无合成缓冲\n", id)
		return
	}
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[dump-backing] %v\n", err)
		return
	}
	defer f.Close()
	var hdr [8]byte
	binary.LittleEndian.PutUint32(hdr[:4], uint32(b.W()))
	binary.LittleEndian.PutUint32(hdr[4:], uint32(b.H()))
	if _, err := f.Write(hdr[:]); err != nil {
		fmt.Fprintf(os.Stderr, "[dump-backing] %v\n", err)
		return
	}
	buf := make([]byte, 0, b.W()*4)
	for y := 0; y < b.H(); y++ {
		buf = buf[:0]
		for _, px := range b.Row(y) {
			buf = append(buf, byte(px), byte(px>>8), byte(px>>16), byte(px>>24))
		}
		if _, err := f.Write(buf); err != nil {
			fmt.Fprintf(os.Stderr, "[dump-backing] %v\n", err)
			return
		}
	}
}

// dumpGeom 按 WG_DUMP_GEOM=<path> 导出场景树几何（种类/尺寸/偏移/文本
// 排版宽，全精度），供 A/B 布局等价 oracle 定位首个分叉节点。
func dumpGeom(id string, c *wg.Container) {
	path := os.Getenv("WG_DUMP_GEOM")
	if path == "" {
		return
	}
	root := c.Scene()
	if root == nil {
		return
	}
	f, err := os.Create(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[dump-geom] %v\n", err)
		return
	}
	defer f.Close()
	var walk func(n *scene.Node, depth int)
	walk = func(n *scene.Node, depth int) {
		for i := 0; i < depth; i++ {
			f.WriteString(" ")
		}
		fmt.Fprintf(f, "%v s=%.4f,%.4f o=%.4f,%.4f",
			n.Kind(), n.Size().W, n.Size().H, n.Offset().X, n.Offset().Y)
		if t := n.Text(); t != nil {
			fmt.Fprintf(f, " lw=%.4f src=%s", t.LayoutW, t.Src)
		}
		f.WriteString("\n")
		for _, ch := range n.Children() {
			walk(ch, depth+1)
		}
	}
	walk(root, 0)
	_ = id
}

// layoutCountProbe 按 WG_LAYOUT_COUNT=1 决定是否开启布局计数，
// 返回收尾函数（nil = 未开启）。计数结果打到 stderr：stdout 必须保持
// 纯 JSON 供门禁解析。
func layoutCountProbe(id string, c *wg.Container) func() {
	if os.Getenv("WG_LAYOUT_COUNT") != "1" {
		return nil
	}
	scene.ResetLayoutStats()
	scene.SetLayoutCountEnabled(true)
	return func() {
		scene.SetLayoutCountEnabled(false)
		nodes := 0
		if n := c.Scene(); n != nil {
			nodes = n.Count()
		}
		surfaces := 0
		if r := c.Root(); r != nil {
			surfaces = r.Count()
		}
		fmt.Fprintf(os.Stderr, "[layout-count] id=%s nodes=%d surfaces=%d %s\n",
			id, nodes, surfaces, scene.LayoutStatsSnapshot())
	}
}

// SelfCheckReport 是 --selfcheck 的 JSON 摘要，也是枚举门禁的判定输入。
type SelfCheckReport struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Group     string `json:"group"`
	Demos     int    `json:"demos"`
	APIRows   int    `json:"apiRows"`
	Presented bool   `json:"presented"`
	Nodes     int    `json:"nodes"`
	Degraded  int    `json:"degraded"`
	NonBg     int    `json:"nonBg"`
	OK        bool   `json:"ok"`
	Reason    string `json:"reason,omitempty"`
}

// selfcheck 以 headless 方式出帧并判定：文档页必须真的画出像素、
// 不能有任何静默降级。打印 SelfCheckReport JSON，返回进程退出码。
//
// 这条路径不访问任何 LCL 符号（NewHeadless 无窗口），因此 go test 可以
// 以子进程方式枚举全部功能窗——真窗的像素证据仍由 --shot 提供。
func selfcheck(meta doc.Meta, o options) int {
	rep := SelfCheckReport{
		ID: meta.ID, Title: meta.Title, Group: meta.Group,
		Demos: len(meta.Demos), APIRows: len(meta.API),
	}
	fail := func(reason string) int {
		rep.OK, rep.Reason = false, reason
		printReport(rep)
		return 1
	}
	if len(meta.Demos) == 0 {
		return fail("功能窗至少要有一个演示块")
	}

	opts := wg.DefaultOptions()
	if o.zoom > 0 {
		opts.Scale = o.zoom // 缩放数值自检（缺省 1，门禁枚举口径不变）
	}
	c := wg.NewHeadless(opts)
	c.Resize(o.w, o.h)
	c.MountWidget(doc.Page(meta))
	finishCount := layoutCountProbe(meta.ID, c)
	st, err := c.FrameOnce()
	if finishCount != nil {
		finishCount()
	}
	dumpBacking(meta.ID, c)
	dumpGeom(meta.ID, c)
	if err != nil {
		return fail("出帧失败: " + err.Error())
	}
	rep.Presented = st.Presented
	rep.Nodes = st.Nodes
	rep.Degraded = st.Degraded
	if !st.Presented {
		return fail("首帧未提交（文档页没有可画内容）")
	}
	if st.Degraded > 0 {
		return fail(fmt.Sprintf("文档页有 %d 条指令被降级（能力未实现或后端不支持）", st.Degraded))
	}
	// 交互节点必须声明光标语义（可点却显示箭头属于缺陷）：全部功能窗
	// 的 selfcheck 都跑这条，未来新组件漏声明会在门禁阶段直接失败。
	if v := c.ValidateInteractivity(); len(v) > 0 {
		return fail("交互节点缺少光标语义: " + strings.Join(v, ", "))
	}

	// 像素证据：合成缓冲按 4px 采样，非白像素必须足量（防止整页空白）。
	b := c.Backing()
	if b == nil {
		return fail("合成缓冲不可用")
	}
	px := b.Pix()
	nonBg := 0
	for i := 0; i < len(px); i += 16 { // 每 4 像素采 1 个
		if px[i] != 0xFFFFFFFF {
			nonBg++
		}
	}
	rep.NonBg = nonBg
	if nonBg < 100 {
		return fail(fmt.Sprintf("非背景采样点 %d < 100（页面几乎空白）", nonBg))
	}
	rep.OK = true
	printReport(rep)
	return 0
}

func printReport(rep SelfCheckReport) {
	out, err := json.Marshal(rep)
	if err != nil {
		fmt.Fprintln(os.Stderr, "selfcheck 序列化失败:", err)
		return
	}
	fmt.Println(string(out))
}
