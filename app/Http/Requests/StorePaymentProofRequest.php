<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Enums\PaymentMethod;
use App\Models\Family;
use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class StorePaymentProofRequest extends FormRequest
{
    public function authorize(): bool
    {
        $user = $this->user();
        $family = $user instanceof User ? ($user->currentFamily ?? $user->family) : null;

        return $user instanceof User && $family instanceof Family && $user->belongsToFamily($family);
    }

    /** @return array<string, list<mixed>> */
    public function rules(): array
    {
        return [
            'target_type' => ['required', Rule::in(['contribution', 'campaign_obligation'])],
            'campaign_obligation_id' => ['nullable', 'integer', 'required_if:target_type,campaign_obligation'],
            'amount' => ['required', 'integer', 'min:1'],
            'paid_at' => ['required', 'date', 'before_or_equal:today'],
            'method' => ['required', Rule::in([
                PaymentMethod::BankTransfer->value,
                PaymentMethod::Cash->value,
                PaymentMethod::Other->value,
            ])],
            'reference' => ['nullable', 'string', 'max:120'],
            'notes' => ['nullable', 'string', 'max:1000'],
            'document' => ['required', 'file', 'max:10240'],
            'idempotency_key' => ['required', 'string', 'max:64'],
        ];
    }
}
