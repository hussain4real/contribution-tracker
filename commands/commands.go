package commands

import laravel "go.laravel.com"

var All = []laravel.Command{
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
