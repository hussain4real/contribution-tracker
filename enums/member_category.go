package enums

import "fmt"

type MemberCategory string

const (
	MemberCategoryEmployed   MemberCategory = "employed"
	MemberCategoryUnemployed MemberCategory = "unemployed"
	MemberCategoryStudent    MemberCategory = "student"
)

func AllMemberCategories() []MemberCategory {
	return []MemberCategory{
		MemberCategoryEmployed,
		MemberCategoryUnemployed,
		MemberCategoryStudent,
	}
}

func (c MemberCategory) Valid() bool {
	switch c {
	case MemberCategoryEmployed, MemberCategoryUnemployed, MemberCategoryStudent:
		return true
	default:
		return false
	}
}

func (c MemberCategory) String() string {
	return string(c)
}

func (c MemberCategory) MonthlyAmount() int {
	switch c {
	case MemberCategoryEmployed:
		return 4000
	case MemberCategoryUnemployed:
		return 2000
	case MemberCategoryStudent:
		return 1000
	default:
		return 0
	}
}

func (c MemberCategory) FormattedAmount() string {
	return fmt.Sprintf("₦%s", formatWithCommas(c.MonthlyAmount()))
}

func (c MemberCategory) Label() string {
	switch c {
	case MemberCategoryEmployed:
		return "Employed"
	case MemberCategoryUnemployed:
		return "Unemployed"
	case MemberCategoryStudent:
		return "Student"
	default:
		return string(c)
	}
}

func (c MemberCategory) LabelWithAmount() string {
	return fmt.Sprintf("%s (%s/month)", c.Label(), c.FormattedAmount())
}

func formatWithCommas(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var out []byte
	rem := len(s) % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
	}
	for i := rem; i < len(s); i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, s[i:i+3]...)
	}
	return string(out)
}
