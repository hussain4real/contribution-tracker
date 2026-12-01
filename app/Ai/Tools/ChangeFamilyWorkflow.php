<?php

declare(strict_types=1);

namespace App\Ai\Tools;

use App\Models\Family;
use App\Models\User;
use App\Services\AiFamilyWorkflows;
use App\Services\AiToolApprovals;
use Illuminate\Contracts\JsonSchema\JsonSchema;
use Illuminate\Validation\ValidationException;
use Laravel\Ai\Approvals\Approval;
use Laravel\Ai\Concerns\InteractsWithApprovals;
use Laravel\Ai\Contracts\Approvable;
use Laravel\Ai\Contracts\Tool;
use Laravel\Ai\Tools\Request;
use Symfony\Component\HttpKernel\Exception\HttpExceptionInterface;

class ChangeFamilyWorkflow implements Approvable, Tool
{
    use InteractsWithApprovals;

    /** @param array<string, string> $approved */
    public function __construct(private User $actor, private Family $family, private array $approved) {}

    public function description(): string
    {
        $available = [];
        foreach (app(AiFamilyWorkflows::class)->available($this->actor, $this->family, 'change') as $action => $fields) {
            $available[] = $action.'('.implode(', ', $fields).')';
        }

        return 'Propose a family change for the user to approve. Use exact IDs and supplied values. Available actions and input fields: '.implode('; ', $available).'.';
    }

    public function schema(JsonSchema $schema): array
    {
        return [
            'operation' => $schema->string()->required(),
            'input' => $schema->string()->description('JSON object containing the operation’s listed fields.')->required(),
        ];
    }

    protected function needsApproval(Request $request): Approval|bool
    {
        try {
            $request->validate(['operation' => 'required|string|max:80', 'input' => 'required|string|max:5000']);
            $operation = $request->string('operation')->toString();
            app(AiFamilyWorkflows::class)->changeData($this->actor, $this->family, $operation, $request->string('input')->toString());

            return Approval::required(str($operation)->headline()->toString());
        } catch (ValidationException|HttpExceptionInterface $exception) {
            return false;
        }
    }

    public function handle(Request $request): string
    {
        try {
            $request->validate(['operation' => 'required|string|max:80', 'input' => 'required|string|max:5000']);
            $family = Family::query()->findOrFail($this->family->id);
            $approvals = app(AiToolApprovals::class);
            $membership = $approvals->membership($this->actor, $family);
            $workflows = app(AiFamilyWorkflows::class);
            $operation = $request->string('operation')->toString();
            $arguments = $request->string('input')->toString();
            $workflows->changeData($this->actor, $family, $operation, $arguments);
            if (! $approvals->consume($membership, class_basename($this), $request, $this->approved)) {
                return json_encode(['error' => 'Use the app’s approval controls for this change.'], JSON_THROW_ON_ERROR);
            }

            $result = $workflows->apply($this->actor, $family, $operation, $arguments);
        } catch (ValidationException $exception) {
            $result = ['error' => $exception->getMessage()];
        } catch (HttpExceptionInterface $exception) {
            $result = ['error' => 'This action is unavailable for your family or permissions.'];
        }

        return json_encode($result, JSON_THROW_ON_ERROR);
    }
}
