<?php

declare(strict_types=1);

namespace App\Http\Requests\Branches;

use App\Enums\FamilyPermission;
use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;

class SyncBranchMembersRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user() instanceof User
            && $this->user()->hasFamilyPermission(FamilyPermission::BranchesManage);
    }

    /** @return array<string, list<string>> */
    public function rules(): array
    {
        return [
            'member_user_ids' => ['present', 'array'],
            'member_user_ids.*' => ['integer'],
            'officer_user_ids' => ['sometimes', 'array'],
            'officer_user_ids.*' => ['integer'],
            'make_primary' => ['sometimes', 'boolean'],
        ];
    }
}
