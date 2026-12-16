package diag

import (
	"fmt"
	"path/filepath"

	"github.com/energye/lcl/wg/raster/textdraw"
	"github.com/energye/lcl/wg/text"
	tsfont "github.com/energye/lcl/wg/third_party/go-text/typesetting/font"
)

// defaultTextProbeSample 覆盖 Win7 上报告缺字的真实字符串（app 订单表）。
const defaultTextProbeSample = "状态筛选 无线键盘 机械鼠标 显示器 集线器 降噪耳机 固态硬盘 网络摄像头 已发货 处理中 客户 下单时间 金额 数量 商品"

func firstGlyph(lay *text.Layout) (uint32, *tsfont.Face) {
	if lay == nil {
		return 0, nil
	}
	for _, line := range lay.Lines {
		for _, g := range line.Glyphs {
			return g.GID, g.Face
		}
	}
	return 0, nil
}

// TextProbe 逐字形打印物理字体与三级掩版可达性。
//
// 输出每行：rune、字体文件、face 索引、GID、三级掩版
// （C=ClearType / A=ALIASED / O=轮廓回退）与掩版尺寸。缺字排障用：
// 若 C/A 失败而 O 成功，说明走了轮廓回退；三档全失败才是无字形。
func TextProbe(sample string) int {
	if sample == "" {
		sample = defaultTextProbeSample
	}
	PreparePlatform()
	f := text.DefaultFont(14)
	fmt.Printf("textprobe: font=%q size=%.0f dpi=%.2f\n", f.Family, f.Size, text.DPIScale())
	seen := map[string]bool{}
	var clearN, aliasN, outlineN, missingN, total int
	for _, r := range sample {
		if r == ' ' {
			continue
		}
		gid, face := firstGlyph(text.LayoutText(string(r), f, text.Options{}))
		if face == nil {
			fmt.Printf("%q  无字体\n", r)
			missingN++
			continue
		}
		file, index, okLoc := text.FaceLocation(face)
		if !okLoc {
			fmt.Printf("%q  字体不可定位\n", r)
			missingN++
			continue
		}
		base := filepath.Base(file)
		key := fmt.Sprintf("%s#%d/%d", base, index, gid)
		if seen[key] {
			continue
		}
		seen[key] = true
		total++
		clear, alias, outline, w, h, okP := textdraw.ProbeMaskStages(face, gid, f.Size)
		if !okP {
			fmt.Printf("%q  %s#%d gid=%d  后端不支持三级探测\n", r, base, index, gid)
			continue
		}
		mark := func(b bool) string {
			if b {
				return "✓"
			}
			return "✗"
		}
		stage := "ClearType"
		switch {
		case clear:
			clearN++
		case alias:
			aliasN++
			stage = "ALIASED"
		case outline:
			outlineN++
			stage = "轮廓回退"
		default:
			missingN++
			stage = "无字形"
		}
		fmt.Printf("%q  %s#%d gid=%d  C=%s A=%s O=%s  %dx%d  → %s\n",
			r, base, index, gid, mark(clear), mark(alias), mark(outline), w, h, stage)
	}
	fmt.Printf("textprobe: glyphs=%d clear=%d aliased=%d outline=%d missing=%d\n",
		total, clearN, aliasN, outlineN, missingN)
	if missingN > 0 {
		return 1
	}
	return 0
}
