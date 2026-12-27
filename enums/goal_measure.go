package enums

type GoalMeasure string

const (
	GoalMeasureNetSavings    GoalMeasure = "net_savings"
	GoalMeasureContributions GoalMeasure = "contributions"
)

func AllGoalMeasures() []GoalMeasure {
	return []GoalMeasure{
		GoalMeasureNetSavings,
		GoalMeasureContributions,
	}
}

func (m GoalMeasure) Valid() bool {
	switch m {
	case GoalMeasureNetSavings, GoalMeasureContributions:
		return true
	default:
		return false
	}
}

func (m GoalMeasure) String() string {
	return string(m)
}

func (m GoalMeasure) Label() string {
	switch m {
	case GoalMeasureNetSavings:
		return "Net savings"
	case GoalMeasureContributions:
		return "Contributions received"
	default:
		return string(m)
	}
}
