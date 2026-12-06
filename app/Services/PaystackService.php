<?php

declare(strict_types=1);

namespace App\Services;

use Illuminate\Http\Client\ConnectionException;
use Illuminate\Http\Client\PendingRequest;
use Illuminate\Http\Client\Response;
use Illuminate\Support\Facades\Http;
use Illuminate\Support\Facades\Log;
use RuntimeException;
use Throwable;

class PaystackService
{
    private string $baseUrl;

    private string $secretKey;

    public function __construct()
    {
        $baseUrl = config('services.paystack.base_url', 'https://api.paystack.co');
        $secretKey = config('services.paystack.secret_key', '');

        $this->baseUrl = is_string($baseUrl) ? $baseUrl : 'https://api.paystack.co';
        $this->secretKey = is_string($secretKey) ? $secretKey : '';
    }

    public function isConfigured(): bool
    {
        $publicKey = config('services.paystack.public_key');

        return is_string($publicKey) && filled($publicKey) && filled($this->secretKey);
    }

    /**
     * Initialize a transaction.
     *
     * @param  array{email: string, amount: int, reference?: string, callback_url?: string, subaccount?: string, bearer?: string, metadata?: array<string, mixed>}  $data
     * @return array<string, mixed>
     */
    public function initializeTransaction(array $data): array
    {
        return $this->post('/transaction/initialize', $data);
    }

    /**
     * Charge a reusable Paystack authorization code.
     *
     * @param  array{authorization_code: string, email: string, amount: int, reference: string, subaccount?: string, bearer?: string, metadata?: array<string, mixed>}  $data
     * @return array<string, mixed>
     */
    public function chargeAuthorization(array $data): array
    {
        return $this->post('/transaction/charge_authorization', $data);
    }

    /**
     * Verify a transaction by reference.
     *
     * @return array<string, mixed>
     */
    public function verifyTransaction(string $reference): array
    {
        return $this->get("/transaction/verify/{$reference}");
    }

    /**
     * Create a Paystack subaccount for a family.
     *
     * @param  array{business_name: string, bank_code: string, account_number: string, percentage_charge: float}  $data
     * @return array<string, mixed>
     */
    public function createSubaccount(array $data): array
    {
        return $this->post('/subaccount', $data);
    }

    /**
     * Update a Paystack subaccount.
     *
     * @param  array{business_name?: string, bank_code?: string, account_number?: string, percentage_charge?: float}  $data
     * @return array<string, mixed>
     */
    public function updateSubaccount(string $subaccountCode, array $data): array
    {
        return $this->put("/subaccount/{$subaccountCode}", $data);
    }

    /**
     * List available banks.
     *
     * @return array<string, mixed>
     */
    public function listBanks(string $currency = 'NGN'): array
    {
        return $this->get('/bank', ['currency' => $currency, 'perPage' => 100]);
    }

    /**
     * Resolve a bank account number to get account name.
     *
     * @return array<string, mixed>
     */
    public function resolveAccountNumber(string $accountNumber, string $bankCode): array
    {
        return $this->get('/bank/resolve', [
            'account_number' => $accountNumber,
            'bank_code' => $bankCode,
        ]);
    }

    /**
     * Create a subscription plan on Paystack.
     *
     * @param  array{name: string, amount: int, interval: string}  $data
     * @return array<string, mixed>
     */
    public function createPlan(array $data): array
    {
        return $this->post('/plan', $data);
    }

    /**
     * Create a subscription for a customer.
     *
     * @param  array{customer: string, plan: string}  $data
     * @return array<string, mixed>
     */
    public function createSubscription(array $data): array
    {
        return $this->post('/subscription', $data);
    }

    /**
     * Disable (cancel) a subscription.
     *
     * @param  array{code: string, token: string}  $data
     * @return array<string, mixed>
     */
    public function disableSubscription(array $data): array
    {
        return $this->post('/subscription/disable', $data);
    }

    /**
     * Create or fetch a Paystack customer.
     *
     * @param  array{email: string, first_name?: string, last_name?: string}  $data
     * @return array<string, mixed>
     */
    public function createCustomer(array $data): array
    {
        return $this->post('/customer', $data);
    }

    /**
     * Verify a webhook signature.
     */
    public function verifyWebhookSignature(string $payload, string $signature, ?string $timestampedSignature = null, bool $authenticatedRelay = false): bool
    {
        $signingSecret = config('services.paystack.webhook_signing_secret');
        if (is_string($signingSecret) && $signingSecret !== '') {
            if ($timestampedSignature !== null) {
                return $this->verifyTimestampedWebhookSignature($payload, $timestampedSignature, $signingSecret, $authenticatedRelay);
            }

            if (! $authenticatedRelay) {
                return false;
            }
        }

        $webhookSecret = config('services.paystack.webhook_secret');

        if (! is_string($webhookSecret) || $webhookSecret === '') {
            Log::warning('Paystack webhook secret not configured');

            return false;
        }

        if (config('d1-staging.webhooks.paystack_signing_secret')) {
            if (strlen($signature) > 4096 || preg_match('/^t=(\d{10})((?:,v1=whk_[A-Za-z0-9]+:[a-f0-9]{128})+)$/iD', $signature, $parts) !== 1) {
                return false;
            }
            $computed = hash_hmac('sha512', $parts[1].'.'.$payload, $webhookSecret);
            foreach (explode(',', substr($parts[2], 1)) as $entry) {
                if (hash_equals($computed, strtolower(substr($entry, -128)))) {
                    return true;
                }
            }

            return false;
        }

        $computed = hash_hmac('sha512', $payload, $webhookSecret);

        return hash_equals($computed, $signature);
    }

    private function verifyTimestampedWebhookSignature(string $payload, string $signature, string $signingSecret, bool $authenticatedRelay): bool
    {
        if (strlen($signature) > 4096) {
            return false;
        }

        $timestamp = null;
        $digests = [];
        foreach (explode(',', $signature) as $value) {
            $part = trim($value);
            if (str_starts_with($part, 't=')) {
                if ($timestamp !== null || preg_match('/^t=([0-9]{10})$/D', $part, $matches) !== 1) {
                    return false;
                }

                $timestamp = $matches[1];
            } elseif (preg_match('/^v1=whk_[a-zA-Z0-9_-]+:([a-fA-F0-9]{128})$/D', $part, $matches) === 1) {
                $digests[] = strtolower($matches[1]);
            }
        }

        if ($timestamp === null || (! $authenticatedRelay && abs(now()->getTimestamp() - (int) $timestamp) > 300)) {
            return false;
        }

        $computed = hash_hmac('sha512', $timestamp.'.'.$payload, $signingSecret);
        foreach ($digests as $digest) {
            if (hash_equals($computed, $digest)) {
                return true;
            }
        }

        return false;
    }

    /**
     * Send a GET request to the Paystack API.
     *
     * @param  array<string, mixed>  $query
     * @return array<string, mixed>
     */
    private function get(string $endpoint, array $query = []): array
    {
        $response = $this->client()->get($this->baseUrl.$endpoint, $query);

        return $this->handleResponse($response, $endpoint);
    }

    /**
     * Send a POST request to the Paystack API.
     *
     * @param  array<string, mixed>  $data
     * @return array<string, mixed>
     */
    private function post(string $endpoint, array $data = []): array
    {
        $response = $this->client()->post($this->baseUrl.$endpoint, $data);

        return $this->handleResponse($response, $endpoint);
    }

    /**
     * Send a PUT request to the Paystack API.
     *
     * @param  array<string, mixed>  $data
     * @return array<string, mixed>
     */
    private function put(string $endpoint, array $data = []): array
    {
        $response = $this->client()->put($this->baseUrl.$endpoint, $data);

        return $this->handleResponse($response, $endpoint);
    }

    private function client(): PendingRequest
    {
        return Http::withToken($this->secretKey)
            ->acceptJson()
            ->connectTimeout(10)
            ->timeout(30)
            ->retry(3, 100, fn (Throwable $e): bool => $e instanceof ConnectionException, throw: false);
    }

    /**
     * Handle the API response.
     *
     * @return array<string, mixed>
     *
     * @throws RuntimeException
     */
    private function handleResponse(Response $response, string $endpoint): array
    {
        $body = $this->stringKeyedArray($response->json());

        if ($response->failed()) {
            $message = $body['message'] ?? 'Unknown Paystack API error';
            $message = is_scalar($message) ? (string) $message : 'Unknown Paystack API error';

            Log::error('Paystack API error', [
                'endpoint' => $endpoint,
                'status' => $response->status(),
                'message' => $message,
            ]);

            throw new RuntimeException("Paystack API error: {$message}", $response->status());
        }

        return $body;
    }

    /**
     * @return array<string, mixed>
     */
    private function stringKeyedArray(mixed $value): array
    {
        $items = [];

        foreach (is_array($value) ? $value : [] as $key => $item) {
            if (is_string($key)) {
                $items[$key] = $item;
            }
        }

        return $items;
    }
}
