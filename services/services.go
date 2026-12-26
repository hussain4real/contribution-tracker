package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/agents"
	"app/githubrelease"
	"app/paystack"
	"app/whatsapp"
)

type Services struct {
	Paystack      *paystack.Client
	WhatsApp      *whatsapp.Client
	GitHubRelease *githubrelease.Service
	AiUsage       *agents.AiUsage
	AiPricing     *agents.ModelsDevPricing
	AiDrafts      *agents.AiActionDrafts
	AiWorkflows   *agents.AiFamilyWorkflows
	AiApprovals   *agents.AiToolApprovals
}

func New(env *config.Env, app *laravel.App) Services {
	return Services{
		Paystack:      paystack.NewClient(),
		WhatsApp:      whatsapp.NewClient(),
		GitHubRelease: githubrelease.NewService(),
		AiUsage:       agents.NewAiUsage(),
		AiPricing:     agents.NewModelsDevPricing(),
		AiDrafts:      agents.NewAiActionDrafts(),
		AiWorkflows:   agents.NewAiFamilyWorkflows(),
		AiApprovals:   agents.NewAiToolApprovals(),
	}
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}
