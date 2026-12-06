<?php

declare(strict_types=1);

namespace App\Http\Requests;

use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;

class SyncHouseholdMembersRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user() instanceof User && $this->user()->canManageMembers();
    }

    /** @return array<string, list<string>> */
    public function rules(): array
    {
        return [
            'membership_ids' => ['present', 'array'],
            'membership_ids.*' => ['integer'],
        ];
    }
}
