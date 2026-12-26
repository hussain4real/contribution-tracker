package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
	&Inspire{},
	&BackfillPhaseOneTwo{},
	&DispatchAutopayCharges{},
	&DispatchDueContributionReminders{},
	&DispatchScheduledReports{},
	&GenerateExpenseDrafts{},
	&GenerateMonthlyContributions{},
	&InstallPaymentRiskModel{},
	&OnboardNgoFamily{},
	&PurgeArchivedFamilies{},
	&ScorePaymentRisk{},
	&SendContributionReminders{},
	&SyncBackupsToGoogleDrive{},
}
