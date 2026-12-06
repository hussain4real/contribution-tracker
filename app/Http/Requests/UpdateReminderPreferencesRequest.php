<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Models\User;
use App\Support\MemberNotificationPreferences;
use Illuminate\Contracts\Validation\ValidationRule;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class UpdateReminderPreferencesRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user() instanceof User;
    }

    /**
     * @return array<string, ValidationRule|array<mixed>|string>
     */
    public function rules(): array
    {
        return [
            'channels' => ['present', 'array'],
            'channels.*' => ['string', 'distinct', Rule::in(MemberNotificationPreferences::AllChannels)],
            'reminder_types' => ['nullable', 'array'],
            'reminder_types.*' => ['string', 'distinct', Rule::in(MemberNotificationPreferences::AllTypes)],
            'digest_frequency' => ['nullable', 'string', Rule::in(MemberNotificationPreferences::DigestFrequencies)],
            'quiet_hours_enabled' => ['nullable', 'boolean'],
            'quiet_hours_start' => ['nullable', 'date_format:H:i'],
            'quiet_hours_end' => ['nullable', 'date_format:H:i'],
            'timezone' => ['nullable', 'timezone'],
        ];
    }
}
