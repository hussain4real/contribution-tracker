<?php

declare(strict_types=1);

namespace App\Http\Requests;

use Illuminate\Contracts\Validation\ValidationRule;
use Illuminate\Foundation\Http\FormRequest;

class InitiatePaymentRequest extends FormRequest
{
    /**
     * Determine if the user is authorized to make this request.
     */
    public function authorize(): bool
    {
        return $this->user() !== null;
    }

    /**
     * Get the validation rules that apply to the request.
     *
     * @return array<string, ValidationRule|array<mixed>|string>
     */
    public function rules(): array
    {
        return [
            'contribution_ids' => ['nullable', 'array', 'min:1', 'required_without:campaign_obligation_id'],
            'contribution_ids.*' => ['integer', 'exists:contributions,id'],
            'campaign_obligation_id' => ['nullable', 'integer', 'required_without:contribution_ids', 'prohibits:contribution_ids'],
            'custom_amount' => ['nullable', 'integer', 'min:1'],
            'expected_contribution_amount_kobo' => ['required', 'integer', 'min:1'],
            'expected_gross_amount_kobo' => ['required', 'integer', 'min:1'],
            'save_authorization' => ['nullable', 'boolean'],
        ];
    }
}
