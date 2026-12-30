package commands

import (
	"context"
	"flag"

	"go.laravel.com/console"
	"go.laravel.com/queue"

	"app/jobs"
)

type DispatchTrialWelcomes struct {
	dryRun bool
}

func (*DispatchTrialWelcomes) Name() string { return "trials:dispatch-welcomes" }

func (*DispatchTrialWelcomes) Description() string {
	return "Queue Family plan welcomes for newly eligible verified administrators"
}

func (cmd *DispatchTrialWelcomes) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&cmd.dryRun, "dry-run", false, "Count eligible administrators without queuing mail")
}

func (cmd *DispatchTrialWelcomes) Run(ctx context.Context, c *console.Console) error {
	candidates, err := jobs.TrialWelcomeCandidates(ctx)
	if err != nil {
		return err
	}
	if !cmd.dryRun {
		for _, job := range candidates {
			if _, err := queue.Dispatch(ctx, job); err != nil {
				return err
			}
		}
	}
	c.Infof("Eligible trial welcomes: %d (dry run: %t).", len(candidates), cmd.dryRun)
	return nil
}
