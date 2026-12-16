//go:build gateprobe

package probes

// 双壳数值 A/B（backend-split P1 验收，plan §5）：
//
//	同一 app 页、同客户端尺寸、同 S：
//	  两壳各自 `app --audit failed=0`
//	  + Container.Snapshot() 全帧逐像素 diff 比例 ≤ 0.10%
//	  + 关键区域采样色差 ≤ 1 级。
//
// 审计 grab（Container.Snapshot）与注入（Container.PushEvent）本就与壳无关，
// 因此同一 spec 在两壳上原样跑；对比产物落 .shots/ab/{lcl,win32}/app。

import (
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"testing"
)

func abModuleRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件")
	}
	// wg/internal/gate/probes/shell_ab_test.go → 向上四级到模块根（lcl）。
	dir := filepath.Dir(thisFile)
	for i := 0; i < 4; i++ {
		dir = filepath.Dir(dir)
	}
	return dir
}

func abLoadPNG(t *testing.T, path string) image.Image {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("打开 %s 失败: %v", path, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatalf("解码 %s 失败: %v", path, err)
	}
	return img
}

// TestProbeShellAB 双壳 app 审计 + Snapshot 全帧逐像素 A/B。
func TestProbeShellAB(t *testing.T) {
	root := abModuleRoot(t)
	runAudit := func(host string) string {
		out := filepath.Join(".shots", "ab", host, "app")
		if err := os.RemoveAll(filepath.Join(root, out)); err != nil {
			t.Fatalf("清理 %s 失败: %v", out, err)
		}
		cmd := exec.Command("go", "run", "./wg/examples/app", "--audit", "--host="+host)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "WG_AUDIT_OUT="+out)
		if b, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("host=%s audit 退出非 0: %v\n%s", host, err, b)
		}
		data, err := os.ReadFile(filepath.Join(root, out, "report.json"))
		if err != nil {
			t.Fatalf("host=%s 缺少 report.json: %v", host, err)
		}
		var rep struct {
			Spec       string `json:"spec"`
			Failed     int    `json:"failed"`
			SpecFailed int    `json:"specFailed"`
		}
		if err := json.Unmarshal(data, &rep); err != nil {
			t.Fatalf("host=%s report 解析失败: %v", host, err)
		}
		if rep.Spec == "" || rep.Failed != 0 || rep.SpecFailed != 0 {
			t.Fatalf("host=%s 审计未全绿: spec=%q failed=%d specFailed=%d",
				host, rep.Spec, rep.Failed, rep.SpecFailed)
		}
		return filepath.Join(root, out)
	}

	lclDir := runAudit("lcl")
	w32Dir := runAudit("win32")

	pages := func(dir string) []string {
		m, err := filepath.Glob(filepath.Join(dir, "page-*.png"))
		if err != nil || len(m) == 0 {
			t.Fatalf("缺少页面快照: %s", dir)
		}
		sort.Strings(m)
		return m
	}
	lclPages, w32Pages := pages(lclDir), pages(w32Dir)
	if len(lclPages) != len(w32Pages) {
		t.Fatalf("页数不一致: lcl=%d win32=%d", len(lclPages), len(w32Pages))
	}

	var totalAll, diffAll, worstGrid int
	for i := range lclPages {
		a := abLoadPNG(t, lclPages[i])
		b := abLoadPNG(t, w32Pages[i])
		ba, bb := a.Bounds(), b.Bounds()
		if ba != bb {
			t.Fatalf("第 %d 页尺寸不一致: lcl=%v win32=%v", i, ba, bb)
		}
		var total, diff, gridMax int
		for y := ba.Min.Y; y < ba.Max.Y; y++ {
			for x := ba.Min.X; x < ba.Max.X; x++ {
				r1, g1, b1, a1 := a.At(x, y).RGBA()
				r2, g2, b2, a2 := b.At(x, y).RGBA()
				d := 0
				for _, v := range []int{
					int(r1>>8) - int(r2>>8),
					int(g1>>8) - int(g2>>8),
					int(b1>>8) - int(b2>>8),
					int(a1>>8) - int(a2>>8),
				} {
					if v < 0 {
						v = -v
					}
					if v > d {
						d = v
					}
				}
				total++
				if d > 0 {
					diff++
				}
				if (x-ba.Min.X)%16 == 0 && (y-ba.Min.Y)%16 == 0 && d > gridMax {
					gridMax = d
				}
			}
		}
		totalAll += total
		diffAll += diff
		if gridMax > worstGrid {
			worstGrid = gridMax
		}
		t.Logf("page %d: %v size total=%d diff=%d (%.4f%%) grid16MaxDelta=%d",
			i, ba, total, diff, float64(diff)*100/float64(total), gridMax)
	}

	ratio := float64(diffAll) / float64(totalAll)
	const maxDiffRatio = 0.0010 // 0.10%
	if ratio > maxDiffRatio {
		t.Fatalf("全帧逐像素 diff 比例 %.4f%% 超过阈值 %.2f%%（diff=%d/%d）",
			ratio*100, maxDiffRatio*100, diffAll, totalAll)
	}
	// 关键区域采样色差 ≤ 1 级（16px 网格全域采样）。
	if worstGrid > 1 {
		t.Fatalf("关键区采样色差 %d 超过 1 级", worstGrid)
	}
	fmt.Printf("[shell-ab] PASS total=%d diff=%d (%.4f%%) grid16MaxDelta=%d\n",
		totalAll, diffAll, ratio*100, worstGrid)
}
