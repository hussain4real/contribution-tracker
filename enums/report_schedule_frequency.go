package enums

import "time"

type ReportScheduleFrequency string

const (
	ReportScheduleFrequencyDaily   ReportScheduleFrequency = "daily"
	ReportScheduleFrequencyWeekly  ReportScheduleFrequency = "weekly"
	ReportScheduleFrequencyMonthly ReportScheduleFrequency = "monthly"
)

func AllReportScheduleFrequencies() []ReportScheduleFrequency {
	return []ReportScheduleFrequency{
		ReportScheduleFrequencyDaily,
		ReportScheduleFrequencyWeekly,
		ReportScheduleFrequencyMonthly,
	}
}

func (f ReportScheduleFrequency) Valid() bool {
	switch f {
	case ReportScheduleFrequencyDaily, ReportScheduleFrequencyWeekly, ReportScheduleFrequencyMonthly:
		return true
	default:
		return false
	}
}

func (f ReportScheduleFrequency) String() string {
	return string(f)
}

func (f ReportScheduleFrequency) Label() string {
	switch f {
	case ReportScheduleFrequencyDaily:
		return "Daily"
	case ReportScheduleFrequencyWeekly:
		return "Weekly"
	case ReportScheduleFrequencyMonthly:
		return "Monthly"
	default:
		return string(f)
	}
}

func (f ReportScheduleFrequency) NextRun(from time.Time) time.Time {
	switch f {
	case ReportScheduleFrequencyDaily:
		return from.AddDate(0, 0, 1)
	case ReportScheduleFrequencyWeekly:
		return from.AddDate(0, 0, 7)
	case ReportScheduleFrequencyMonthly:
		return addMonthNoOverflow(from)
	default:
		return from
	}
}

func addMonthNoOverflow(t time.Time) time.Time {
	year, month, day := t.Date()
	nextMonth := month + 1
	nextYear := year
	if nextMonth > time.December {
		nextMonth = time.January
		nextYear++
	}
	// Day 0 of the following month yields the last day of nextMonth.
	lastDay := time.Date(nextYear, nextMonth+1, 0, 0, 0, 0, 0, t.Location()).Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(nextYear, nextMonth, day, t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), t.Location())
}
