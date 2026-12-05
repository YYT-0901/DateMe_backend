package service

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"strings"
	"time"
)

func toolField(kind, description string) map[string]any {
	return map[string]any{"type": kind, "description": description}
}

func assistantTools() []any {
	return assistantToolsFor(DefaultLanguage)
}

func assistantToolsFor(lang string) []any {
	tool := func(name, description string, properties map[string]any, required ...string) any {
		return map[string]any{"type": "function", "function": map[string]any{
			"name": name, "description": description,
			"parameters": map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false},
		}}
	}
	if lang == EnglishLanguage {
		return []any{
			tool("list_records", "List the user's friends, bookings, or notifications (up to 50 items); pass after with next_cursor to paginate.", map[string]any{
				"kind":  map[string]any{"type": "string", "enum": []string{"friends", "bookings", "notifications"}},
				"after": toolField("string", "Previous page next_cursor; omit for the first page"),
			}, "kind"),
			tool("read_calendar", "Read the user's or a confirmed friend's calendar with server-side privacy filtering; up to 31 days per call.", map[string]any{
				"user_id": toolField("string", "Confirmed friend ID; omit for the user's own calendar"),
				"from":    toolField("string", "Start timestamp in RFC3339 with timezone offset"),
				"to":      toolField("string", "End timestamp in RFC3339 with timezone offset"),
			}, "from", "to"),
			tool("prepare_schedule", "Prepare a pending confirmation card without executing it. Requires explicit title, date, start time, and whole-hour duration; ask first if missing.", map[string]any{
				"kind":      map[string]any{"type": "string", "enum": []string{"activity", "booking"}},
				"friend_id": toolField("string", "Required for booking; look up friends first and clarify duplicate names"),
				"title":     toolField("string", "Explicit activity title from the user"),
				"day":       toolField("string", "Local date YYYY-MM-DD in the user's timezone"),
				"time":      toolField("string", "Local 24-hour start time HH:MM in the user's timezone"),
				"hours":     toolField("integer", "Explicit positive whole number of hours; do not invent"),
				"place":     toolField("string", "Location; omit if not provided"),
				"notes":     toolField("string", "Notes; omit if not provided"),
			}, "kind", "title", "day", "time", "hours"),
			tool("prepare_availability", "Prepare a pending confirmation card for the user's booking availability. Omit day for daily defaults; include day to override that date. enabled=false closes bookings.", map[string]any{
				"day":     toolField("string", "Optional YYYY-MM-DD date"),
				"enabled": toolField("boolean", "Whether bookings are open"),
				"start":   toolField("string", "Local start time HH:MM; still required when pausing daily defaults"),
				"end":     toolField("string", "Local end time HH:MM; supports 24:00"),
			}, "enabled"),
		}
	}
	return []any{
		tool("list_records", "查询本人好友、本人参与的预约或本人通知，最多50条；next_cursor存在时可用after翻页。", map[string]any{
			"kind":  map[string]any{"type": "string", "enum": []string{"friends", "bookings", "notifications"}},
			"after": toolField("string", "上一页next_cursor，首页省略"),
		}, "kind"),
		tool("read_calendar", "查询本人或已确认好友的日历，保留服务端隐私过滤；每次最多31天。", map[string]any{
			"user_id": toolField("string", "好友真实ID，本人可省略"),
			"from":    toolField("string", "RFC3339含时区偏移的开始时刻"),
			"to":      toolField("string", "RFC3339含时区偏移的结束时刻"),
		}, "from", "to"),
		tool("prepare_schedule", "准备一张待用户按钮确认的操作卡片，不执行。必须已明确标题、日期、时间和时长；缺失先追问。", map[string]any{
			"kind":      map[string]any{"type": "string", "enum": []string{"activity", "booking"}},
			"friend_id": toolField("string", "booking必填，必须先查询好友，重名先澄清"),
			"title":     toolField("string", "用户明确的活动标题"),
			"day":       toolField("string", "用户时区当地日期 YYYY-MM-DD"),
			"time":      toolField("string", "用户时区当地开始时间 HH:MM，24小时制"),
			"hours":     toolField("integer", "用户明确的正整数小时数，不能自行假定"),
			"place":     toolField("string", "地点，未提供则省略"),
			"notes":     toolField("string", "备注，未提供则省略"),
		}, "kind", "title", "day", "time", "hours"),
		tool("prepare_availability", "准备本人开放时间的待确认卡片。day省略修改每日默认；有day只覆盖该日期。enabled=false关闭开放。", map[string]any{
			"day":     toolField("string", "可选的YYYY-MM-DD日期"),
			"enabled": toolField("boolean", "是否开放"),
			"start":   toolField("string", "当地开始时间HH:MM；默认设置关闭时仍需保留明确时间"),
			"end":     toolField("string", "当地结束时间HH:MM，支持24:00"),
		}, "enabled"),
	}
}

func decodeAssistantArgs(raw string, dst any) error {
	if !strings.HasPrefix(strings.TrimSpace(raw), "{") {
		return bad("invalid_request")
	}
	d := json.NewDecoder(bytes.NewBufferString(raw))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(new(any)) != io.EOF {
		return bad("invalid_request")
	}
	return nil
}

func assistantScheduleCommand(raw, zone string, now time.Time) (string, Command, error) {
	var in struct {
		Kind     string `json:"kind"`
		FriendID string `json:"friend_id"`
		Title    string `json:"title"`
		Day      string `json:"day"`
		Time     string `json:"time"`
		Hours    int64  `json:"hours"`
		Place    string `json:"place"`
		Notes    string `json:"notes"`
	}
	if err := decodeAssistantArgs(raw, &in); err != nil {
		return "", Command{}, err
	}
	c := Command{Title: in.Title, Place: in.Place, Notes: in.Notes, Owner: in.FriendID}
	if (in.Kind != "activity" && in.Kind != "booking") || (in.Kind == "booking" && in.FriendID == "") || (in.Kind == "activity" && in.FriendID != "") {
		return "", c, bad("invalid_request")
	}
	if err := validText(c); err != nil {
		return "", c, err
	}
	day, err := time.Parse("2006-01-02", in.Day)
	minutes, clockErr := minute(in.Time)
	loc, zoneErr := time.LoadLocation(zone)
	if err != nil || day.Year() < 1000 || clockErr != nil || minutes >= 1440 || zoneErr != nil || in.Hours < 1 || in.Hours > math.MaxInt64/int64(time.Hour) {
		return "", c, bad("invalid_time")
	}
	start, ok := localBoundary(day, minutes, loc)
	if !ok {
		return "", c, bad("invalid_local_time")
	}
	end := start.Add(time.Duration(in.Hours) * time.Hour)
	if end.Year() > 9999 {
		return "", c, bad("invalid_time")
	}
	c.Start, c.End = instant(start), instant(end)
	if _, _, err := parseRange(c, now, true); err != nil {
		return "", c, err
	}
	if in.Kind == "booking" {
		return "bookings", c, nil
	}
	return "activities", c, nil
}

func assistantAvailabilityCommand(raw string) (string, Command, error) {
	var in struct {
		Day     string `json:"day"`
		Enabled *bool  `json:"enabled"`
		Start   string `json:"start"`
		End     string `json:"end"`
	}
	if err := decodeAssistantArgs(raw, &in); err != nil {
		return "", Command{}, err
	}
	c := Command{Day: in.Day, Start: in.Start, End: in.End, Mode: "custom"}
	if in.Enabled == nil {
		return "", c, bad("invalid_request")
	}
	if in.Day == "" {
		if _, err := hoursRule("", "", in.Start, in.End, false); err != nil {
			return "", c, err
		}
		c.DefaultAvailability = &HoursPreference{Enabled: *in.Enabled, Start: in.Start, End: in.End}
		return "availability/default", c, nil
	}
	day, err := time.Parse("2006-01-02", in.Day)
	if err != nil || day.Year() < 1000 {
		return "", c, bad("invalid_time")
	}
	if !*in.Enabled {
		c.Mode = "closed"
		c.Start, c.End = "", ""
	}
	if _, err := hoursRule("", in.Day, c.Start, c.End, !*in.Enabled); err != nil {
		return "", c, err
	}
	return "availability", c, nil
}

func (s *Service) assistantRead(ctx context.Context, user string, call assistantFunction) (any, error) {
	switch call.Name {
	case "list_records":
		var in struct {
			Kind  string `json:"kind"`
			After string `json:"after"`
		}
		if err := decodeAssistantArgs(call.Arguments, &in); err != nil {
			return nil, err
		}
		opts := AgentPageOptions{Limit: 50, After: in.After}
		switch in.Kind {
		case "friends":
			return s.AgentFriends(ctx, user, opts)
		case "bookings":
			return s.AgentBookings(ctx, user, opts)
		case "notifications":
			return s.AgentNotices(ctx, user, opts)
		}
	case "read_calendar":
		var in struct {
			UserID string `json:"user_id"`
			From   string `json:"from"`
			To     string `json:"to"`
		}
		if err := decodeAssistantArgs(call.Arguments, &in); err != nil {
			return nil, err
		}
		from, e1 := time.Parse(time.RFC3339, in.From)
		to, e2 := time.Parse(time.RFC3339, in.To)
		if e1 != nil || e2 != nil {
			return nil, bad("invalid_time_range")
		}
		if in.UserID == "" {
			in.UserID = user
		}
		return s.AgentCalendar(ctx, user, in.UserID, from, to)
	}
	return nil, bad("unsupported_tool")
}
