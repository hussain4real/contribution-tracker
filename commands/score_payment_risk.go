package commands

import (
	"context"
	"flag"
	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/model"
	"regexp"
	"strconv"
	"strings"

	"app/models"
	"app/paymentrisk"
)

var periodPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

type ScorePaymentRisk struct {
	period string
}

func (*ScorePaymentRisk) Name() string { return "payment-risk:score" }
func (*ScorePaymentRisk) Description() string {
	return "Store advisory payment-risk predictions for one family and period"
}

func (cmd *ScorePaymentRisk) Flags(flags *flag.FlagSet) {
	flags.StringVar(&cmd.period, "period", "", "Contribution period in YYYY-MM format")
}

func (*ScorePaymentRisk) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "family", Description: "Family ID or slug", Required: true},
	}
}

func (cmd *ScorePaymentRisk) Run(ctx context.Context, c *console.Console) error {
	if len(c.Args) == 0 || strings.TrimSpace(c.Args[0]) == "" {
		c.Error("A family ID or slug is required.")
		return console.Exit(1)
	}
	familyKey := strings.TrimSpace(c.Args[0])
	period := strings.TrimSpace(cmd.period)
	if period == "" {
		period = date.Now(ctx).UTC().Format("2006-01")
	}
	if !periodPattern.MatchString(period) {
		c.Error("The --period option must use YYYY-MM format.")
		return console.Exit(1)
	}

	family, err := model.Query[models.Family]().WhereEq("slug", familyKey).First(ctx)
	if err != nil {
		if id, parseErr := strconv.ParseInt(familyKey, 10, 64); parseErr == nil {
			family, err = model.Find[models.Family](ctx, id)
		}
	}
	if err != nil {
		c.Error("The requested family was not found.")
		return console.Exit(1)
	}

	year, _ := strconv.Atoi(period[:4])
	month, _ := strconv.Atoi(period[5:7])

	res, err := paymentrisk.NewScoreFamilyPaymentRisk(nil, nil, nil).Handle(ctx, &family, year, month)
	if err != nil {
		c.Error(err.Error())
		return console.Exit(1)
	}

	c.Table(
		[]string{"Created", "Existing", "Unavailable", "Pooled", "Scored"},
		[][]string{{
			strconv.Itoa(res.Created),
			strconv.Itoa(res.Existing),
			strconv.Itoa(res.Unavailable),
			strconv.Itoa(res.Pooled),
			strconv.Itoa(res.Scored),
		}},
	)
	return nil
}
