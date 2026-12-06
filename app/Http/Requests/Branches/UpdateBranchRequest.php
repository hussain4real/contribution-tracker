<?php

declare(strict_types=1);

namespace App\Http\Requests\Branches;

use App\Enums\FamilyPermission;
use App\Models\User;
use Illuminate\Foundation\Http\FormRequest;

class UpdateBranchRequest extends FormRequest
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
            'name' => ['required', 'string', 'max:120'],
            'code' => ['nullable', 'string', 'max:32'],
        ];
    }
}
