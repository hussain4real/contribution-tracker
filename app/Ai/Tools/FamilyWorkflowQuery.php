<?php

declare(strict_types=1);

namespace App\Ai\Tools;

use App\Models\Family;
use App\Models\User;
use App\Services\AiFamilyWorkflows;
use Illuminate\Contracts\JsonSchema\JsonSchema;
use Illuminate\Validation\ValidationException;
use Laravel\Ai\Contracts\Tool;
use Laravel\Ai\Tools\Request;
use Symfony\Component\HttpKernel\Exception\HttpExceptionInterface;

class FamilyWorkflowQuery implements Tool
{
    /** @param 'read'|'review' $mode */
    public function __construct(private User $actor, private Family $family, private string $mode) {}

    public function name(): string
    {
        return $this->mode === 'read' ? 'query_family_workflow' : 'prepare_financial_review';
    }

    public function description(): string
    {
        $workflows = app(AiFamilyWorkflows::class)->available($this->actor, $this->family, $this->mode);
        $purpose = $this->mode === 'read'
            ? 'Read fresh family data or link to an existing screen. Screen links include billing, archive_workspace, managed_member, online_payment, import_bank_statement, upload_expense_document, family_report_export, bank_details and account_security.'
            : 'Prepare a financial proposal for the user to review and submit on its FamilyFunds screen.';
        $available = [];
        foreach ($workflows as $action => $fields) {
            $available[] = $action.'('.implode(', ', $fields).')';
        }

        return $purpose.' Available actions and input fields: '.implode('; ', $available).'. Use exact IDs from query results.';
    }

    public function schema(JsonSchema $schema): array
    {
        return [
            'operation' => $schema->string()->required(),
            'input' => $schema->string()->description('JSON object using the listed fields. Use {} for an action without fields.')->required(),
        ];
    }

    public function handle(Request $request): string
    {
        try {
            $request->validate(['operation' => 'required|string|max:80', 'input' => 'required|string|max:5000']);
            $family = Family::query()->findOrFail($this->family->id);
            $workflows = app(AiFamilyWorkflows::class);
            $result = $this->mode === 'read'
                ? $workflows->read($this->actor, $family, $request->string('operation')->toString(), $request->string('input')->toString())
                : $workflows->prepareReview($this->actor, $family, $request->string('operation')->toString(), $request->string('input')->toString());
        } catch (ValidationException $exception) {
            $result = ['error' => $exception->getMessage()];
        } catch (HttpExceptionInterface $exception) {
            $result = ['error' => 'This action is unavailable for your family or permissions.'];
        }

        return json_encode($result, JSON_THROW_ON_ERROR);
    }
}
