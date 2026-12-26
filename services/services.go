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
		Paystack: paystack.NewClient(paystack.Config{
			BaseURL:              env.String("PAYSTACK_BASE_URL", paystack.DefaultBaseURL),
			SecretKey:            env.String("PAYSTACK_SECRET_KEY"),
			PublicKey:            env.String("PAYSTACK_PUBLIC_KEY"),
			WebhookSecret:        env.String("PAYSTACK_WEBHOOK_SECRET"),
			WebhookSigningSecret: env.String("PAYSTACK_WEBHOOK_SIGNING_SECRET"),
		}),
		WhatsApp: whatsapp.NewClient(whatsapp.Config{
			BaseURL:            env.String("WHATSAPP_BASE_URL", whatsapp.DefaultBaseURL),
			APIVersion:         env.String("WHATSAPP_API_VERSION", whatsapp.DefaultAPIVersion),
			PhoneNumberID:      env.String("WHATSAPP_PHONE_NUMBER_ID"),
			BusinessAccountID:  env.String("WHATSAPP_BUSINESS_ACCOUNT_ID"),
			AccessToken:        env.String("WHATSAPP_ACCESS_TOKEN"),
			WebhookVerifyToken: env.String("WHATSAPP_WEBHOOK_VERIFY_TOKEN"),
			AppSecret:          env.String("WHATSAPP_APP_SECRET"),
			RateLimitPerMinute: env.Int("WHATSAPP_RATE_LIMIT_PER_MINUTE", whatsapp.DefaultRateLimitPerMinute),
			PaymentReceipt: whatsapp.TemplateConfig{
				Name:     env.String("WHATSAPP_PAYMENT_RECEIPT_TEMPLATE_NAME", "payment_receipt"),
				Language: env.String("WHATSAPP_PAYMENT_RECEIPT_TEMPLATE_LANGUAGE", "en"),
			},
			Invitation: whatsapp.TemplateConfig{
				Name:     env.String("WHATSAPP_INVITATION_TEMPLATE_NAME"),
				Language: env.String("WHATSAPP_INVITATION_TEMPLATE_LANGUAGE", "en"),
			},
			Onboarding: whatsapp.TemplateConfig{
				Name:     env.String("WHATSAPP_ONBOARDING_TEMPLATE_NAME"),
				Language: env.String("WHATSAPP_ONBOARDING_TEMPLATE_LANGUAGE", "en"),
			},
		}),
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
