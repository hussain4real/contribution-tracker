<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Models\Family;
use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class StorePaymentDisputeRequest extends FormRequest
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
            'disputable_type' => ['required', Rule::in(['contribution', 'payment_batch', 'campaign_obligation'])],
            'disputable_id' => ['required', 'integer', 'min:1'],
            'subject' => ['required', 'string', 'min:3', 'max:160'],
            'description' => ['required', 'string', 'min:5', 'max:2000'],
        ];
    }
}
