<?php

declare(strict_types=1);

namespace App\Http\Requests;

use Illuminate\Contracts\Validation\ValidationRule;
use Illuminate\Foundation\Http\FormRequest;
use Illuminate\Validation\Rule;

class StreamAiChatRequest extends FormRequest
{
    /**
     * Determine if the user is authorized to make this request.
     */
    public function authorize(): bool
    {
        return true;
    }

    /**
     * Get the validation rules that apply to the request.
     *
     * @return array<string, ValidationRule|array<mixed>|string>
     */
    public function rules(): array
    {
        return [
            'message' => ['required_without:decisions', 'prohibits:decisions', 'string', 'max:5000'],
            'conversation_id' => ['required_with:decisions', 'nullable', 'string', 'max:36'],
            'approval_message_id' => ['required_with:decisions', 'uuid'],
            'decisions' => ['required_without:message', 'prohibits:message', 'array', 'min:1', 'max:20'],
            'decisions.*' => ['required', Rule::in(['approve', 'reject'])],
        ];
    }

    /** @return array<string, 'approve'|'reject'> */
    public function approvalDecisions(): array
    {
        $decisions = [];
        foreach ($this->array('decisions') as $call => $action) {
            abort_unless(is_string($call) && in_array($action, ['approve', 'reject'], true), 422);
            $decisions[$call] = $action;
        }

        return $decisions;
    }
}
