package appui

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Team-Quaver/quaver-astra/internal/backend"
)

// 榜单期次回溯（近三个月）：期次拼法与 Typhoeus-go / 主项目一致——
// 周榜 YYYY_W（ISO 周），日榜 YYYY-MM-DD，实时榜 YYYYMMDDHH。
// 周次可用集合来自上游 history.year / history.sub_period：实测有些周榜缺周
// （例如国乐榜 2026 年第 40 周），直接拉这些期次会被 QQ 拒签，所以不能按周
// 盲目生成，必须按 history 给出的周次表过滤。

var (
	topWeekPeriodRe = regexp.MustCompile(`^\d{4}_\d{1,2}$`)
	topDayPeriodRe  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	topHourPeriodRe = regexp.MustCompile(`^\d{10}$`)
)

type topPeriodOption struct {
	Value string // 传给 ?period= 的值；"" 表示最新一期
	Label string // 下拉框显示文案
}

// topPeriodDockW 是期次下拉在 dock 槽位里的宽度：下拉文字比「搜索框+三档排序」
// 窄得多，用 songDockW(374) 会空出一大块底色；188 足够放下「1月2日–1月8日」标签
// 与下拉箭头，同时避免窄窗过早撞到 songDockLeftMin。
const topPeriodDockW = 188

// toplistHistoryAllowTitles 是按清单收窄回溯榜单的唯一开关：
// nil（或空切片）表示不额外按标题收窄，只看上游 history_supported 口径。
// 用户确认具体榜单清单后只需填这里的 trim 后标题，UI 其它地方不用动。
var toplistHistoryAllowTitles []string

// toplistHistorySupported 收敛「哪些榜显示期次回溯」。
// 详情接口 info 不下发 history_supported 布尔，但上游 compat.go 的判定就是
// period != "" || len(history.year)>0 || len(history.sub_period)>0，这里同口径。
func toplistHistorySupported(info backend.ToplistInfo) bool {
	if len(toplistHistoryAllowTitles) > 0 {
		key := strings.TrimSpace(info.Title)
		found := false
		for _, allow := range toplistHistoryAllowTitles {
			if strings.TrimSpace(allow) == key {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if strings.TrimSpace(info.Period) != "" {
		return true
	}
	return len(info.History.Year) > 0 || len(info.History.SubPeriod) > 0
}

// topPeriodKind 判定榜单回溯粒度：0 周、1 日、2 小时级实时。
// 优先看 period 形态，其次 update_type（0 周 / 1 日 / 2 实时）。
func topPeriodKind(updateType int, period string) int {
	p := strings.TrimSpace(period)
	switch {
	case topWeekPeriodRe.MatchString(p):
		return 0
	case topHourPeriodRe.MatchString(p):
		return 2
	case topDayPeriodRe.MatchString(p):
		return 1
	}
	switch updateType {
	case 0, 1, 2:
		return updateType
	default:
		return 1
	}
}

const topDayMillis = 24 * time.Hour

func utcDay(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func parseTopDay(s string) (time.Time, bool) {
	if !topDayPeriodRe.MatchString(s) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation("2006-01-02", s, time.UTC)
	return t, err == nil
}

func mondayOf(d time.Time) time.Time {
	day := (int(d.Weekday()) + 6) % 7 // Mon=0 … Sun=6
	return d.AddDate(0, 0, -day)
}

func isoWeekStart(year, week int) time.Time {
	jan4 := utcDay(year, time.January, 4)
	monday := mondayOf(jan4)
	return monday.AddDate(0, 0, (week-1)*7)
}

func isoWeekOf(d time.Time) (int, int) {
	// ISO 周以周四所在年为准，周数为该年第一个周四起的周序。
	day := (int(d.Weekday()) + 6) % 7
	thursday := d.AddDate(0, 0, 3-day)
	year := thursday.Year()
	jan4 := utcDay(year, time.January, 4)
	jan4Day := (int(jan4.Weekday()) + 6) % 7
	firstThursday := jan4.AddDate(0, 0, 3-jan4Day)
	week := int(thursday.Sub(firstThursday)/(7*topDayMillis)) + 1
	return year, week
}

func topDayLabel(d, today time.Time) string {
	base := fmt.Sprintf("%d月%d日", int(d.Month()), d.Day())
	same := func(a, b time.Time) bool {
		return a.Year() == b.Year() && a.Month() == b.Month() && a.Day() == b.Day()
	}
	if same(d, today) {
		return base + " · 今天"
	}
	if same(d, today.AddDate(0, 0, -1)) {
		return base + " · 昨天"
	}
	if d.Year() != today.Year() {
		return fmt.Sprintf("%d年%s", d.Year(), base)
	}
	return base
}

func topWeekLabel(start time.Time, today time.Time) string {
	end := start.AddDate(0, 0, 6)
	label := fmt.Sprintf("%d月%d日–%d月%d日", int(start.Month()), start.Day(), int(end.Month()), end.Day())
	if start.Year() != today.Year() {
		return fmt.Sprintf("%d年%s", start.Year(), label)
	}
	return label
}

func topPeriodCaption(p string) string {
	p = strings.TrimSpace(p)
	if d, ok := parseTopDay(p); ok {
		return fmt.Sprintf("%d月%d日", int(d.Month()), d.Day())
	}
	if m := topWeekPeriodRe.FindString(p); m != "" {
		var y, w int
		fmt.Sscanf(p, "%d_%d", &y, &w)
		return fmt.Sprintf("%d 年第 %d 周", y, w)
	}
	if topHourPeriodRe.MatchString(p) {
		var y, m, d, h int
		fmt.Sscanf(p, "%4d%2d%2d%2d", &y, &m, &d, &h)
		return fmt.Sprintf("%d月%d日 %02d 时", m, d, h)
	}
	return p
}

// recentToplistPeriods 生成可选期次：「最新一期」在前，其后是近三个月
// （今天往前推三个自然月到今天）可选的历史期次，最新在前、去重。
func recentToplistPeriods(info backend.ToplistInfo, now time.Time) []topPeriodOption {
	today := utcDay(now.Year(), now.Month(), now.Day())
	cutoff := today.AddDate(0, -3, 0)
	out := []topPeriodOption{{Value: "", Label: "最新一期"}}
	seen := map[string]bool{"": true}
	appendOpt := func(value, label string) {
		if seen[value] {
			return
		}
		seen[value] = true
		out = append(out, topPeriodOption{Value: value, Label: label})
	}

	switch topPeriodKind(info.UpdateType, info.Period) {
	case 0:
		type weekRow struct {
			value string
			start time.Time
		}
		rows := make([]weekRow, 0, 14)
		years, weeks := info.History.Year, info.History.SubPeriod
		for i := 0; i < len(years) && i < len(weeks); i++ {
			for _, w := range weeks[i] {
				// 上游个别老年份周表尾部带 0（占位/缺周），YYYY_0 会被拒签。
				if w < 1 || w > 53 {
					continue
				}
				start := isoWeekStart(years[i], w)
				if start.AddDate(0, 0, 6).Before(cutoff) || start.After(today.AddDate(0, 0, 7)) {
					continue
				}
				rows = append(rows, weekRow{value: fmt.Sprintf("%d_%d", years[i], w), start: start})
			}
		}
		// history 为空但确是周更榜时，仍按 ISO 周生成近三个月周次兜底。
		if len(rows) == 0 {
			for start := mondayOf(today); !start.Before(cutoff); start = start.AddDate(0, 0, -7) {
				y, w := isoWeekOf(start)
				rows = append(rows, weekRow{value: fmt.Sprintf("%d_%d", y, w), start: start})
			}
		}
		sort.SliceStable(rows, func(i, j int) bool { return rows[i].start.After(rows[j].start) })
		for _, r := range rows {
			appendOpt(r.value, topWeekLabel(r.start, today))
		}
	case 2:
		// 实时榜时间粒度是小时，近三个月有 2000+ 小时：下拉只列到「天」，
		// 过去每天取 23 点档、今天取当前最新小时（口径与主项目一致）。
		p := strings.TrimSpace(info.Period)
		for d := today; !d.Before(cutoff); d = d.AddDate(0, 0, -1) {
			compact := fmt.Sprintf("%04d%02d%02d", d.Year(), int(d.Month()), d.Day())
			value := compact + "23"
			if d.Equal(today) {
				if len(p) == 10 && strings.HasPrefix(p, compact) {
					value = p
				} else {
					value = compact + fmt.Sprintf("%02d", now.Hour())
				}
			}
			appendOpt(value, topDayLabel(d, today))
		}
	default:
		for d := today; !d.Before(cutoff); d = d.AddDate(0, 0, -1) {
			appendOpt(d.Format("2006-01-02"), topDayLabel(d, today))
		}
		// 当前期若比客户端日期更新（跨时区/切日提前），补进列表避免选中项落空。
		if latest, ok := parseTopDay(info.Period); ok {
			key := latest.Format("2006-01-02")
			if !seen[key] {
				out = append([]topPeriodOption{{Value: "", Label: "最新一期"}, {Value: key, Label: topDayLabel(latest, today)}}, out[1:]...)
			}
		}
	}
	return out
}

// toplistPeriodLabeler 给 ui.SelectOpenNamed 提供 value → label 映射；
// 选中值不在当前选项表里时退回可读期次文案，不显示空白。
func toplistPeriodLabeler(opts []topPeriodOption) func(string) string {
	m := make(map[string]string, len(opts))
	for _, o := range opts {
		m[o.Value] = o.Label
	}
	return func(v string) string {
		if l, ok := m[v]; ok {
			return l
		}
		if v == "" {
			return "最新一期"
		}
		return topPeriodCaption(v)
	}
}
