package services

import (
	"context"
	"strings"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/agents"
	"app/githubrelease"
	"app/paystack"
	"app/whatsapp"
)

// AppConfig holds application-specific environment settings read once at startup.
type AppConfig struct {
	AllowRegistration        bool
	VAPIDPublicKey           string
	VAPIDPrivateKey          string
	VAPIDSubject             string
	PasskeysAllowedOrigins   string
	GA4MeasurementID         string
	CloudflareAnalyticsToken string
	WhatsAppVoiceDirectory   string
	TrialWelcomeFrom         string

	BackupArchivePassword string
	BackupName            string
	BackupRcloneEnabled   bool
	BackupRcloneBinary    string
	BackupRcloneRemote    string
	BackupRcloneTimeout   time.Duration

	AdminEmail    string
	AdminPassword string
	AdminName     string
	FamilyName    string

	PaystackFeePolicy     string
	PaystackFeeBps        int64
	PaystackFeeFixedKobo  int64
	PaystackFeeWaiverKobo int64
	PaystackFeeCapKobo    int64

	GitHubReleasesOwner string
	GitHubReleasesRepo  string
	GitHubReleasesToken string
}

type Services struct {
	Config        AppConfig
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
	rcloneTimeoutSec := env.Int("BACKUP_RCLONE_TIMEOUT", 3600)
	if rcloneTimeoutSec <= 0 {
		rcloneTimeoutSec = 3600
	}

	appCfg := AppConfig{
		AllowRegistration:        env.Bool("ALLOW_REGISTRATION", true),
		VAPIDPublicKey:           strings.TrimSpace(env.String("VAPID_PUBLIC_KEY")),
		VAPIDPrivateKey:          strings.TrimSpace(env.String("VAPID_PRIVATE_KEY")),
		VAPIDSubject:             strings.TrimSpace(env.String("VAPID_SUBJECT")),
		PasskeysAllowedOrigins:   strings.TrimSpace(env.String("PASSKEYS_ALLOWED_ORIGINS")),
		GA4MeasurementID:         strings.TrimSpace(env.String("GA4_MEASUREMENT_ID")),
		CloudflareAnalyticsToken: strings.TrimSpace(env.String("CLOUDFLARE_ANALYTICS_TOKEN")),
		WhatsAppVoiceDirectory:   strings.TrimSpace(env.String("WHATSAPP_VOICE_DIR")),
		TrialWelcomeFrom:         strings.TrimSpace(env.String("TRIAL_WELCOME_FROM")),

		BackupArchivePassword: env.String("BACKUP_ARCHIVE_PASSWORD"),
		BackupName:            strings.TrimSpace(env.String("BACKUP_NAME", "familyfund")),
		BackupRcloneEnabled:   env.Bool("BACKUP_RCLONE_ENABLED", false),
		BackupRcloneBinary:    strings.TrimSpace(env.String("BACKUP_RCLONE_BINARY", "/usr/bin/rclone")),
		BackupRcloneRemote:    strings.TrimSpace(env.String("BACKUP_RCLONE_REMOTE")),
		BackupRcloneTimeout:   time.Duration(rcloneTimeoutSec) * time.Second,

		AdminEmail:    strings.TrimSpace(env.String("ADMIN_EMAIL")),
		AdminPassword: env.String("ADMIN_PASSWORD"),
		AdminName:     strings.TrimSpace(env.String("ADMIN_NAME", "Super Admin")),
		FamilyName:    strings.TrimSpace(env.String("FAMILY_NAME", "My Family")),

		PaystackFeePolicy:     strings.TrimSpace(env.String("PAYSTACK_FEE_POLICY", paystack.DefaultFeePolicy)),
		PaystackFeeBps:        nonNegativeInt64(env.Int("PAYSTACK_LOCAL_FEE_BASIS_POINTS", paystack.DefaultLocalFeeBasisPoints)),
		PaystackFeeFixedKobo:  nonNegativeInt64(env.Int("PAYSTACK_LOCAL_FEE_FIXED_KOBO", paystack.DefaultLocalFeeFixedKobo)),
		PaystackFeeWaiverKobo: nonNegativeInt64(env.Int("PAYSTACK_LOCAL_FEE_FIXED_WAIVER_THRESHOLD_KOBO", paystack.DefaultLocalFeeWaiverThreshold)),
		PaystackFeeCapKobo:    nonNegativeInt64(env.Int("PAYSTACK_LOCAL_FEE_CAP_KOBO", paystack.DefaultLocalFeeCapKobo)),

		GitHubReleasesOwner: strings.TrimSpace(env.String("GITHUB_RELEASES_OWNER")),
		GitHubReleasesRepo:  strings.TrimSpace(env.String("GITHUB_RELEASES_REPO")),
		GitHubReleasesToken: strings.TrimSpace(env.String("GITHUB_RELEASES_TOKEN")),
	}

	ghCfg := githubrelease.Config{
		Owner:              appCfg.GitHubReleasesOwner,
		Repo:               appCfg.GitHubReleasesRepo,
		Token:              appCfg.GitHubReleasesToken,
		CacheFreshTTL:      time.Duration(max(1, env.Int("GITHUB_RELEASES_CACHE_FRESH_TTL", 600))) * time.Second,
		CacheStaleTTL:      time.Duration(max(1, env.Int("GITHUB_RELEASES_CACHE_STALE_TTL", 3600))) * time.Second,
		IncludePrereleases: env.Bool("GITHUB_RELEASES_INCLUDE_PRERELEASES", true),
		Max:                env.Int("GITHUB_RELEASES_MAX", 50),
		IncludeBody:        env.Bool("GITHUB_RELEASES_INCLUDE_BODY", true),
	}

	return Services{
		Config: appCfg,
		Paystack: paystack.NewClient(paystack.Config{
			BaseURL:              env.String("PAYSTACK_BASE_URL", paystack.DefaultBaseURL),
			RestrictedKey:        env.String("PAYSTACK_RESTRICTED_KEY"),
			WebhookSigningSecret: env.String("PAYSTACK_WEBHOOK_SIGNING_SECRET"),
		}),
		WhatsApp: whatsapp.NewClient(whatsapp.Config{
			BaseURL:            env.String("WHATSAPP_BASE_URL", whatsapp.DefaultBaseURL),
			APIVersion:         env.String("WHATSAPP_API_VERSION", whatsapp.DefaultAPIVersion),
			PhoneNumberID:      env.String("WHATSAPP_PHONE_NUMBER_ID"),
			DisplayPhone:       env.String("WHATSAPP_DISPLAY_PHONE"),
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
		GitHubRelease: githubrelease.NewService(ghCfg),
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

func nonNegativeInt64(v int) int64 {
	if v < 0 {
		return 0
	}
	return int64(v)
}
