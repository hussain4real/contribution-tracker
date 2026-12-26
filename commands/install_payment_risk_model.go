package commands

import (
	"context"
	"flag"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"

	"app/paymentrisk"
)

type InstallPaymentRiskModel struct {
	activate bool
}

func (*InstallPaymentRiskModel) Name() string { return "payment-risk:install" }
func (*InstallPaymentRiskModel) Description() string {
	return "Validate and install an immutable offline-trained payment-risk artifact"
}

func (cmd *InstallPaymentRiskModel) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.activate, "activate", false, "Activate the model after validation")
}

func (*InstallPaymentRiskModel) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "artifact", Description: "Path to a payment-risk model.json artifact", Required: true},
	}
}

func (cmd *InstallPaymentRiskModel) Run(ctx context.Context, c *console.Console) error {
	if len(c.Args) == 0 || strings.TrimSpace(c.Args[0]) == "" {
		c.Error("An artifact path is required.")
		return console.Exit(1)
	}

	m, err := paymentrisk.NewInstallPaymentRiskModel(nil).Handle(ctx, c.Args[0], cmd.activate)
	if err != nil {
		c.Error(err.Error())
		return console.Exit(1)
	}

	eligible := "no"
	if m.ActivationEligible {
		eligible = "yes"
	}
	active := "no"
	if m.IsActive {
		active = "yes"
	}
	c.Table(
		[]string{"Version", "Checksum", "Eligible", "Active"},
		[][]string{{m.Version, m.ArtifactSHA256, eligible, active}},
	)
	return nil
}
