package stats

import (
	"strings"
	"time"
	_ "time/tzdata"
)

// BadRequestError marks invalid query parameters (mapped to HTTP 400).
type BadRequestError struct{ Msg string }

func (e *BadRequestError) Error() string { return e.Msg }

func badRequest(msg string) error { return &BadRequestError{Msg: msg} }

// LoadLocation loads a timezone with graceful fallback to UTC.
func LoadLocation(name string) *time.Location {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Asia/Shanghai"
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// RangeParams describes the resolved time range (local-midnight boundaries).
type RangeParams struct {
	From      time.Time
	To        time.Time
	Start     int64
	End       int64
	PrevStart int64
	PrevEnd   int64
	Days      int
	Loc       *time.Location
	Label     string
	FromDate  string
	ToDate    string
}

// ParseRange resolves range=7d|30d|90d or from=YYYY-MM-DD&to=YYYY-MM-DD in loc.
func ParseRange(rangeParam, fromParam, toParam, tz string, now time.Time) (*RangeParams, error) {
	loc := LoadLocation(tz)
	now = now.In(loc)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	rangeParam = strings.TrimSpace(rangeParam)
	fromParam = strings.TrimSpace(fromParam)
	toParam = strings.TrimSpace(toParam)

	var from, to time.Time
	label := "30d"
	switch {
	case fromParam == "" && toParam == "":
		days := 30
		if rangeParam != "" {
			switch rangeParam {
			case "7d":
				days = 7
			case "30d":
				days = 30
			case "90d":
				days = 90
			default:
				return nil, badRequest("时间范围参数无效，仅支持 7d、30d、90d")
			}
			label = rangeParam
		}
		from = today.AddDate(0, 0, -(days - 1))
		to = today.AddDate(0, 0, 1)
	case fromParam == "" || toParam == "":
		return nil, badRequest("from 和 to 需同时提供")
	default:
		f, err := time.ParseInLocation("2006-01-02", fromParam, loc)
		if err != nil {
			return nil, badRequest("from 日期格式应为 YYYY-MM-DD")
		}
		t, err := time.ParseInLocation("2006-01-02", toParam, loc)
		if err != nil {
			return nil, badRequest("to 日期格式应为 YYYY-MM-DD")
		}
		from = f
		to = t.AddDate(0, 0, 1)
		label = "custom"
	}

	if !to.After(from) {
		return nil, badRequest("结束日期不能早于开始日期")
	}
	days := 0
	for cur := from; cur.Before(to); cur = cur.AddDate(0, 0, 1) {
		days++
		if days > 366 {
			return nil, badRequest("时间范围不能超过 366 天")
		}
	}
	if days == 0 {
		days = 1
	}
	return &RangeParams{
		From:      from,
		To:        to,
		Start:     from.Unix(),
		End:       to.Unix(),
		PrevStart: from.AddDate(0, 0, -days).Unix(),
		PrevEnd:   from.Unix(),
		Days:      days,
		Loc:       loc,
		Label:     label,
		FromDate:  from.Format("2006-01-02"),
		ToDate:    to.AddDate(0, 0, -1).Format("2006-01-02"),
	}, nil
}
