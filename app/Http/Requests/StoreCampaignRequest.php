<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Enums\CampaignAssignmentScope;
use App\Enums\CampaignScheduleType;
use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;
use Illuminate\Validation\Rules\Enum;

class StoreCampaignRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user() instanceof User && $this->user()->canRecordPayments();
    }

    /** @return array<string, list<mixed>> */
    public function rules(): array
    {
        return [
            'name' => ['required', 'string', 'max:160'],
            'description' => ['nullable', 'string', 'max:2000'],
            'schedule_type' => ['required', new Enum(CampaignScheduleType::class)],
            'target_amount' => ['nullable', 'integer', 'min:1'],
            'amount_per_obligation' => ['required', 'integer', 'min:1'],
            'installment_count' => ['nullable', 'integer', 'min:1', 'max:36'],
            'installment_interval' => ['nullable', Rule::in(['monthly', 'quarterly'])],
            'starts_on' => ['required', 'date'],
            'due_date' => ['required', 'date', 'after_or_equal:starts_on'],
            'assignment_scope' => ['required', new Enum(CampaignAssignmentScope::class)],
            'category_ids' => ['nullable', 'array'],
            'category_ids.*' => ['integer'],
            'membership_ids' => ['nullable', 'array'],
            'membership_ids.*' => ['integer'],
            'household_ids' => ['nullable', 'array'],
            'household_ids.*' => ['integer'],
            'idempotency_key' => ['nullable', 'string', 'max:64'],
        ];
    }
}
