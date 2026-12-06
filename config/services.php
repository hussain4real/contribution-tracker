<?php

declare(strict_types=1);

return [

    /*
    |--------------------------------------------------------------------------
    | Third Party Services
    |--------------------------------------------------------------------------
    |
    | This file is for storing the credentials for third party services such
    | as Mailgun, Postmark, AWS and more. This file provides the de facto
    | location for this type of information, allowing packages to have
    | a conventional file to locate the various service credentials.
    |
    */

    'postmark' => [
        'key' => env('POSTMARK_API_KEY'),
    ],

    'resend' => [
        'key' => env('RESEND_API_KEY'),
    ],

    'cloudflare' => [
        'account_id' => env('CLOUDFLARE_MAIL_ACCOUNT_ID'),
        'token' => env('CLOUDFLARE_MAIL_TOKEN'),
    ],

    'ses' => [
        'key' => env('AWS_ACCESS_KEY_ID'),
        'secret' => env('AWS_SECRET_ACCESS_KEY'),
        'region' => env('AWS_DEFAULT_REGION', 'us-east-1'),
    ],

    'slack' => [
        'notifications' => [
            'bot_user_oauth_token' => env('SLACK_BOT_USER_OAUTH_TOKEN'),
            'channel' => env('SLACK_BOT_USER_DEFAULT_CHANNEL'),
        ],
    ],

    'facebook' => [
        'app_id' => env('FACEBOOK_APP_ID'),
    ],

    'github' => [
        'releases' => [
            'owner' => env('GITHUB_RELEASES_OWNER'),
            'repo' => env('GITHUB_RELEASES_REPO'),
            'token' => env('GITHUB_RELEASES_TOKEN'),
            'cache_fresh_ttl' => (int) env('GITHUB_RELEASES_CACHE_FRESH_TTL', 600),
            'cache_stale_ttl' => (int) env('GITHUB_RELEASES_CACHE_STALE_TTL', 3600),
            'include_prereleases' => (bool) env('GITHUB_RELEASES_INCLUDE_PRERELEASES', true),
            'max' => (int) env('GITHUB_RELEASES_MAX', 50),
            'include_body' => (bool) env('GITHUB_RELEASES_INCLUDE_BODY', true),
        ],
    ],

    'paystack' => [
        'secret_key' => env('PAYSTACK_SECRET_KEY'),
        'public_key' => env('PAYSTACK_PUBLIC_KEY'),
        'webhook_secret' => env('PAYSTACK_WEBHOOK_SECRET'),
        'webhook_signing_secret' => env('PAYSTACK_WEBHOOK_SIGNING_SECRET', ''),
        'base_url' => env('PAYSTACK_BASE_URL', 'https://api.paystack.co'),
        'staging_diagnostics' => (bool) env('PAYSTACK_STAGING_DIAGNOSTICS', false),
        'fee_policy' => env('PAYSTACK_FEE_POLICY', 'payer_pays'),
        'local_fee_basis_points' => (int) env('PAYSTACK_LOCAL_FEE_BASIS_POINTS', 150),
        'local_fee_fixed_kobo' => (int) env('PAYSTACK_LOCAL_FEE_FIXED_KOBO', 10000),
        'local_fee_fixed_waiver_threshold_kobo' => (int) env('PAYSTACK_LOCAL_FEE_FIXED_WAIVER_THRESHOLD_KOBO', 250000),
        'local_fee_cap_kobo' => (int) env('PAYSTACK_LOCAL_FEE_CAP_KOBO', 200000),
    ],

    'whatsapp' => [
        'access_token' => env('WHATSAPP_ACCESS_TOKEN'),
        'phone_number_id' => env('WHATSAPP_PHONE_NUMBER_ID'),
        'business_account_id' => env('WHATSAPP_BUSINESS_ACCOUNT_ID'),
        'api_version' => env('WHATSAPP_API_VERSION', 'v25.0'),
        'base_url' => env('WHATSAPP_BASE_URL', 'https://graph.facebook.com'),
        'webhook_verify_token' => env('WHATSAPP_WEBHOOK_VERIFY_TOKEN'),
        'app_secret' => env('WHATSAPP_APP_SECRET'),
        'rate_limit_per_minute' => (int) env('WHATSAPP_RATE_LIMIT_PER_MINUTE', 60),
        'templates' => [
            'payment_receipt' => [
                'name' => env('WHATSAPP_PAYMENT_RECEIPT_TEMPLATE_NAME', 'payment_receipt'),
                'language' => env('WHATSAPP_PAYMENT_RECEIPT_TEMPLATE_LANGUAGE', 'en'),
            ],
            'invitation' => [
                'name' => env('WHATSAPP_INVITATION_TEMPLATE_NAME'),
                'language' => env('WHATSAPP_INVITATION_TEMPLATE_LANGUAGE', 'en'),
            ],
            'onboarding' => [
                'name' => env('WHATSAPP_ONBOARDING_TEMPLATE_NAME'),
                'language' => env('WHATSAPP_ONBOARDING_TEMPLATE_LANGUAGE', 'en'),
            ],
        ],
    ],

];
