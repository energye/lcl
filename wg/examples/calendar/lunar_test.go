package main

// 农历数据/转换的真值测试：fixtures 由 lunar-typescript@1.8.8
//（antd 官方 lunar demo 同源库）生成（testdata/lunar_oracle.json）。

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

type lunarFixtures struct {
	// CNY：每个农历年正月初一的公历 [year, month, day]。
	CNY [][3]int `json:"cny"`
	// Lunar：随机日期样本 [sy, sm, sd, ly, lm(signed), ld, dayName,
	// monthName, ganZhi, shengXiao, yearCN]。
	Lunar [][]any `json:"lunar"`
	// Terms：节气样本 [y, m, d, name]。
	Terms [][4]any `json:"terms"`
	// Holidays：法定节假日当日 [y, m, d, name]。
	Holidays [][4]any `json:"holidays"`
}

func loadLunarFixtures(t *testing.T) lunarFixtures {
	t.Helper()
	data, err := os.ReadFile("testdata/lunar_oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	var f lunarFixtures
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func fixtureInt(t *testing.T, v any) int {
	t.Helper()
	f, ok := v.(float64)
	if !ok {
		t.Fatalf("fixture 非数字: %v", v)
	}
	return int(f)
}

func fixtureStr(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("fixture 非字符串: %v", v)
	}
	return s
}

// 正月初一表：CNY 当日=农历该年正月初一；前一日必须不属于该农历年正月初一。
func TestLunarNewYearTable(t *testing.T) {
	f := loadLunarFixtures(t)
	for _, x := range f.CNY {
		y, m, d := x[0], x[1], x[2]
		if y < 1900 {
			continue // 1899 年春节在公历表范围外（只为映射 1900 年 1 月）
		}
		cny := time.Date(y, time.Month(m), d, 12, 0, 0, 0, time.Local)
		ld, ok := lunarOf(cny)
		if !ok || ld.Year != y || ld.Month != 1 || ld.Day != 1 || ld.Leap {
			t.Fatalf("春节 %04d-%02d-%02d → %+v ok=%v，应农历 %d 年正月初一", y, m, d, ld, ok, y)
		}
		prev, _ := lunarOf(cny.AddDate(0, 0, -1))
		if prev.Year == y && prev.Month == 1 && prev.Day == 1 {
			t.Fatalf("春节前一日 %04d-%02d-%02d 不应是 %d 年正月初一", y, m, d, y)
		}
	}
}

// 随机日期样本：农历年月日/闰/日名/月名/干支/生肖/中文年全字段对拍 oracle。
func TestLunarSamples(t *testing.T) {
	f := loadLunarFixtures(t)
	for _, row := range f.Lunar {
		sy, sm, sd := fixtureInt(t, row[0]), fixtureInt(t, row[1]), fixtureInt(t, row[2])
		wantYear, wantMonthSigned := fixtureInt(t, row[3]), fixtureInt(t, row[4])
		wantDay := fixtureInt(t, row[5])
		wantDayName := fixtureStr(t, row[6])
		wantMonthName := fixtureStr(t, row[7])
		wantGanZhi := fixtureStr(t, row[8])
		wantShengXiao := fixtureStr(t, row[9])
		wantYearCN := fixtureStr(t, row[10])

		dt := time.Date(sy, time.Month(sm), sd, 12, 0, 0, 0, time.Local)
		ld, ok := lunarOf(dt)
		if !ok {
			t.Fatalf("%04d-%02d-%02d 超出农历表范围", sy, sm, sd)
		}
		wantLeap := wantMonthSigned < 0
		wantMonth := wantMonthSigned
		if wantLeap {
			wantMonth = -wantMonthSigned
		}
		// oracle getMonthInChinese：平月如 "九"，闰月已含前缀如 "闰七"。
		wantMonthFull := wantMonthName + "月"
		if ld.Year != wantYear || ld.Month != wantMonth || ld.Leap != wantLeap || ld.Day != wantDay ||
			ld.DayName != wantDayName || ld.MonthName != wantMonthFull ||
			ld.GanZhi != wantGanZhi || ld.ShengXiao != wantShengXiao || ld.YearCN != wantYearCN {
			t.Fatalf("%04d-%02d-%02d 农历 = %+v，oracle = year=%d month=%d(leap=%v) day=%d %s %s %s %s %s",
				sy, sm, sd, ld, wantYear, wantMonth, wantLeap, wantDay, wantDayName, wantMonthName, wantGanZhi, wantShengXiao, wantYearCN)
		}
	}
}

// 节气：全年 24 日逐一命中名称（结构全扫 + 抽样对拍已在夹具生成时校验）。
func TestLunarSolarTerms(t *testing.T) {
	lunarInit()
	if len(lunarData.TermNames) != 24 {
		t.Fatalf("节气名 = %d，应 24", len(lunarData.TermNames))
	}
	for yi, row := range lunarData.TermDays {
		y := lunarData.TermFirstYear + yi
		last := -1
		for k, doy := range row {
			if int(doy) <= last {
				t.Fatalf("%d 年节气日序非递增：%v", y, row)
			}
			last = int(doy)
			dt := time.Date(y, 1, 1, 12, 0, 0, 0, time.Local).AddDate(0, 0, int(doy))
			ld, ok := lunarOf(dt)
			if !ok || ld.Term != lunarData.TermNames[k] {
				t.Fatalf("%d %s 节气 = %q ok=%v，应 %q", y, dt.Format("2006-01-02"), ld.Term, ok, lunarData.TermNames[k])
			}
		}
	}
	// 夹具抽样再对拍一次。
	f := loadLunarFixtures(t)
	for _, row := range f.Terms {
		y, m, d := fixtureInt(t, row[0]), fixtureInt(t, row[1]), fixtureInt(t, row[2])
		want := fixtureStr(t, row[3])
		ld, _ := lunarOf(time.Date(y, time.Month(m), d, 12, 0, 0, 0, time.Local))
		if ld.Term != want {
			t.Fatalf("节气样本 %04d-%02d-%02d = %q，应 %q", y, m, d, ld.Term, want)
		}
	}
}

// 法定节假日当日名（target==day）+ 非节假日为空。
func TestLunarHolidays(t *testing.T) {
	f := loadLunarFixtures(t)
	for _, row := range f.Holidays {
		y, m, d := fixtureInt(t, row[0]), fixtureInt(t, row[1]), fixtureInt(t, row[2])
		want := fixtureStr(t, row[3])
		ld, _ := lunarOf(time.Date(y, time.Month(m), d, 12, 0, 0, 0, time.Local))
		if ld.Holiday != want {
			t.Fatalf("节假日 %04d-%02d-%02d = %q，应 %q", y, m, d, ld.Holiday, want)
		}
	}
	if ld, _ := lunarOf(time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)); ld.Holiday != "" {
		t.Fatalf("2026-11-21 不应有节假日名：%q", ld.Holiday)
	}
}

// 展示文本语义：节假日 > 节气 > 农历日；月格取公历月首日农历月。
func TestLunarDisplayText(t *testing.T) {
	cases := []struct {
		y, m, d int
		want    string
	}{
		{2026, 10, 1, "国庆节"},
		{2026, 11, 7, "立冬"},
		{2026, 11, 22, "小雪"},
		{2026, 11, 21, "十三"},
		{2026, 2, 17, "春节"},
	}
	for _, c := range cases {
		got, ok := lunarCellText(time.Date(c.y, time.Month(c.m), c.d, 12, 0, 0, 0, time.Local))
		if !ok || got != c.want {
			t.Fatalf("%04d-%02d-%02d 格文本 = %q ok=%v，应 %q", c.y, c.m, c.d, got, ok, c.want)
		}
	}
	if got, _ := lunarMonthCellText(time.Date(2026, 9, 15, 12, 0, 0, 0, time.Local)); got != "（七月）" {
		t.Fatalf("2026-09 月格 = %q，应 （七月）", got)
	}
	if got, _ := lunarMonthCellText(time.Date(2026, 2, 3, 12, 0, 0, 0, time.Local)); got != "（腊月）" {
		t.Fatalf("2026-02 月格 = %q，应 （腊月）", got)
	}
	if got := lunarYearLabel(time.Date(2026, 11, 21, 12, 0, 0, 0, time.Local)); got != "二〇二六年（丙午马年） 十月十三" {
		t.Fatalf("状态行 = %q", got)
	}
	// 表范围外：渲染降级为空。
	if _, ok := lunarOf(time.Date(1899, 12, 31, 12, 0, 0, 0, time.Local)); ok {
		t.Fatal("1899-12-31 应超出农历表范围")
	}
	if _, ok := lunarCellText(time.Date(2101, 1, 1, 12, 0, 0, 0, time.Local)); ok {
		t.Fatal("2101-01-01 应超出农历表范围")
	}
}