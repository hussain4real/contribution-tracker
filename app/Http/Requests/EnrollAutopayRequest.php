<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Enums\AutopayAmountPolicy;
use App\Models\Family;
use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rules\Enum;

class EnrollAutopayRequest extends FormRequest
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
            'paystack_authorization_id' => ['required', 'integer', 'min:1'],
            'amount_policy' => ['required', new Enum(AutopayAmountPolicy::class)],
            'fixed_amount' => ['nullable', 'integer', 'min:100', 'required_if:amount_policy,fixed_amount'],
            'max_charge_amount' => ['required', 'integer', 'min:100'],
            'charge_day_of_month' => ['required', 'integer', 'min:1', 'max:28'],
            'consent_accepted' => ['accepted'],
        ];
    }
}
