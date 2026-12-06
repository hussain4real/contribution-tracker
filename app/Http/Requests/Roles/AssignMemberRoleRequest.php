<?php

declare(strict_types=1);

namespace App\Http\Requests\Roles;

use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;

class AssignMemberRoleRequest extends FormRequest
{
    public function authorize(): bool
    {
        return $this->user() instanceof User
            && $this->user()->canManageRoles();
    }

    /** @return array<string, list<string>> */
    public function rules(): array
    {
        return [
            'family_role_id' => ['required', 'integer'],
        ];
    }
}
