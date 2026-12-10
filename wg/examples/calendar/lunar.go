package main

// ── 农历（antd 官方 lunar demo 内容对齐）──────────────────────────
//
// 官方 demo（components/calendar/demo/lunar.tsx，5.29.3）在日期格显示
// 「法定节假日当日名（HolidayUtil target==day）> 节气 > 农历日名」，
// 月格显示公历月首日的农历月名，年份以农历年（干支+生肖）标注。
// wg 以 DateCellRender / MonthCellRender + 状态行复刻内容语义（不引入
// 第三方依赖：数据表由 lunar-typescript@1.8.8——官方 demo 同源库——
// 生成，公历 1900–2100；法定节假日名 2016–2035）。
//
// 差异（见 alignment-cards/calendar.md）：官方迷你卡（fullscreen=false）
// + fullCellRender 的整格替换/周末红字/圆形选中样式不在示例复刻范围。

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

//go:embed testdata/lunar_data.json
var lunarDataJSON []byte

type lunarTableData struct {
	FirstLunarYear  int              `json:"firstLunarYear"`
	NewYear         []int            `json:"newYear"`
	MonthBits       []uint16         `json:"monthBits"`
	Leap            []uint8          `json:"leap"`
	TermFirstYear   int              `json:"termFirstYear"`
	TermDays        [][]uint16       `json:"termDays"`
	TermNames       []string         `json:"termNames"`
	HolidayFirst    int              `json:"holidayFirstYear"`
	HolidayLast     int              `json:"holidayLastYear"`
	Holidays        map[string]string `json:"holidays"`
}

var (
	lunarData lunarTableData
	lunarOnce sync.Once
)

func lunarInit() {
	lunarOnce.Do(func() {
		if err := json.Unmarshal(lunarDataJSON, &lunarData); err != nil {
			panic("lunar data: " + err.Error())
		}
	})
}

var lunarDayNames = [30]string{
	"初一", "初二", "初三", "初四", "初五", "初六", "初七", "初八", "初九", "初十",
	"十一", "十二", "十三", "十四", "十五", "十六", "十七", "十八", "十九", "二十",
	"廿一", "廿二", "廿三", "廿四", "廿五", "廿六", "廿七", "廿八", "廿九", "三十",
}

var lunarMonthNames = [12]string{"正", "二", "三", "四", "五", "六", "七", "八", "九", "十", "冬", "腊"}
var lunarGan = [10]string{"甲", "乙", "丙", "丁", "戊", "己", "庚", "辛", "壬", "癸"}
var lunarZhi = [12]string{"子", "丑", "寅", "卯", "辰", "巳", "午", "未", "申", "酉", "戌", "亥"}
var lunarZodiac = [12]string{"鼠", "牛", "虎", "兔", "龙", "蛇", "马", "羊", "猴", "鸡", "狗", "猪"}

// lunarDate 是公历日期对应的农历信息（表范围内有效）。
type lunarDate struct {
	Year      int    // 农历年
	Month     int    // 1..12
	Leap      bool   // 闰月
	Day       int    // 1..30
	DayName   string // 初一…三十
	MonthName string // 正月 / 闰六月
	GanZhi    string // 丙午
	ShengXiao string // 马
	YearCN    string // 二零二六
	Term      string // 节气（当日，可空）
	Holiday   string // 法定节假日当日名（可空）
}

func solarDaysInYear(y int) int {
	return time.Date(y, 12, 31, 12, 0, 0, 0, time.Local).YearDay()
}

// lunarOf 公历 → 农历（数据覆盖公历 1900–2100；范围外返回 false）。
func lunarOf(t time.Time) (lunarDate, bool) {
	lunarInit()
	y := t.Year()
	if y < 1900 || y > 2100 {
		return lunarDate{}, false
	}
	doy := t.YearDay() - 1
	first := lunarData.FirstLunarYear
	ly := y
	if doy < lunarData.NewYear[y-first] {
		ly = y - 1
	}
	iy := ly - first
	off := doy - lunarData.NewYear[iy]
	if ly != y {
		// 1 月里、春节之前：属于上一农历年，偏移跨公历年。
		off += solarDaysInYear(ly)
	}
	bits := lunarData.MonthBits[iy]
	leap := int(lunarData.Leap[iy])
	count := 12
	if leap > 0 {
		count = 13
	}
	month, day, leapHere := 0, 0, false
	for k := 0; k < count; k++ {
		length := 29
		if bits&(1<<uint(k)) != 0 {
			length = 30
		}
		if off < length {
			switch {
			case leap > 0 && k == leap:
				month, leapHere = leap, true
			case leap > 0 && k > leap:
				month = k
			default:
				month = k + 1
			}
			day = off + 1
			break
		}
		off -= length
	}
	if month == 0 {
		return lunarDate{}, false // 数据异常保护（不应发生）
	}
	ld := lunarDate{
		Year:      ly,
		Month:     month,
		Leap:      leapHere,
		Day:       day,
		DayName:   lunarDayNames[day-1],
		GanZhi:    lunarGan[(ly-4)%10] + lunarZhi[(ly-4)%12],
		ShengXiao: lunarZodiac[(ly-4)%12],
		YearCN:    chineseYear(ly),
	}
	ld.MonthName = lunarMonthNames[month-1] + "月"
	if leapHere {
		ld.MonthName = "闰" + ld.MonthName
	}
	// 节气（公历年内的 24 个节气日，从小寒起）。
	if y >= lunarData.TermFirstYear && y-lunarData.TermFirstYear < len(lunarData.TermDays) {
		for k, d := range lunarData.TermDays[y-lunarData.TermFirstYear] {
			if int(d) == doy {
				ld.Term = lunarData.TermNames[k]
				break
			}
		}
	}
	// 法定节假日当日名（HolidayUtil target==day 语义）。
	if y >= lunarData.HolidayFirst && y <= lunarData.HolidayLast {
		ld.Holiday = lunarData.Holidays[fmt.Sprintf("%04d%02d%02d", y, int(t.Month()), t.Day())]
	}
	return ld, true
}

// chineseYear 农历年份的中文数字（二零二六）。
func chineseYear(y int) string {
	digits := []string{"〇", "一", "二", "三", "四", "五", "六", "七", "八", "九"}
	buf := make([]string, 0, 4)
	for _, c := range fmt.Sprintf("%04d", y) {
		buf = append(buf, digits[c-'0'])
	}
	return buf[0] + buf[1] + buf[2] + buf[3]
}

// lunarCellText 日期格副文本（官方优先级：节假日当日名 > 节气 > 农历日名）。
func lunarCellText(t time.Time) (string, bool) {
	ld, ok := lunarOf(t)
	if !ok {
		return "", false
	}
	switch {
	case ld.Holiday != "":
		return ld.Holiday, true
	case ld.Term != "":
		return ld.Term, true
	}
	return ld.DayName, true
}

// lunarMonthCellText 月格副文本：公历月首日的农历月名（官方月格语义）。
func lunarMonthCellText(t time.Time) (string, bool) {
	first := time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, t.Location())
	ld, ok := lunarOf(first)
	if !ok {
		return "", false
	}
	return "（" + ld.MonthName + "）", true
}

// lunarYearLabel 状态行：农历年（干支+生肖）+ 月日（官方年份标签语义）。
func lunarYearLabel(t time.Time) string {
	ld, ok := lunarOf(t)
	if !ok {
		return "农历数据超出范围（1900–2100）"
	}
	return fmt.Sprintf("%s年（%s%s年） %s%s", ld.YearCN, ld.GanZhi, ld.ShengXiao, ld.MonthName, ld.DayName)
}