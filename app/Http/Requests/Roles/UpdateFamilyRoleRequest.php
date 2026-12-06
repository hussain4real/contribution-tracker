<?php

declare(strict_types=1);

namespace App\Http\Requests\Roles;

use App\Enums\FamilyPermission;
use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;
use Illuminate\Validation\Rules\In;

class UpdateFamilyRoleRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user() instanceof User
            && $this->user()->canManageRoles();
    }

    /** @return array<string, list<string|In>> */
    public function rules(): array
    {
        return [
            'name' => ['required', 'string', 'max:80'],
            'permissions' => ['present', 'array'],
            'permissions.*' => ['string', Rule::in(FamilyPermission::allValues())],
            'all_branches' => ['required', 'boolean'],
        ];
    }
}
