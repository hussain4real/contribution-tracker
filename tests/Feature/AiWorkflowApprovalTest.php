<?php

declare(strict_types=1);

use App\Ai\Tools\ChangeFamilyWorkflow;
use App\Ai\Tools\FamilyWorkflowQuery;
use App\Enums\Role;
use App\Features\AiAssistant;
use App\Mail\FamilyInvitationMail;
use App\Models\Contribution;
use App\Models\ContributionReminderDelivery;
use App\Models\ExpenseRequest;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyGoal;
use App\Models\FamilyInvitation;
use App\Models\FundAdjustment;
use App\Models\User;
use App\Models\WhatsAppMessage;
use App\Services\AiFamilyWorkflows;
use Database\Seeders\PlatformPlanSeeder;
use Illuminate\JsonSchema\JsonSchemaTypeFactory;
use Illuminate\Support\Facades\Mail;
use Inertia\Testing\AssertableInertia as Assert;
use Laravel\Ai\Ai;
use Laravel\Ai\Gateway\FakeTextGateway;
use Laravel\Ai\Responses\Data\ToolCall;
use Laravel\Ai\Tools\Request;
use Laravel\Pennant\Feature;

beforeEach(function () {
    $this->withoutVite();
    $this->family = Family::factory()->create();
    $this->admin = User::factory()->admin()->create(['family_id' => $this->family->id]);
    FamilyCategory::factory()->create(['family_id' => $this->family->id, 'slug' => 'employed']);
    $this->actingAs($this->admin);
    Feature::for($this->admin)->activate(AiAssistant::class);
});

it('uses the SDK approval response to send the exact invitation only once', function () {
    Mail::fake();
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([
        new ToolCall('call_invite', 'SendInvitation', [
            'delivery_method' => 'email',
            'email' => 'invitee@example.test',
            'role' => 'member',
            'category' => 'employed',
        ]),
        'Invitation sent.',
    ]));

    $reply = $this->postJson(route('ai.chat'), ['message' => 'Invite invitee@example.test as an employed member.'])->assertOk();
    expect($reply->streamedContent())->toContain('tool_approval_request');
    $conversation = $reply->baseResponse->headers->get('X-Conversation-Id');
    expect($conversation)->not->toBeNull();
    $this->assertDatabaseCount('family_invitations', 0);
    Mail::assertNothingQueued();

    $page = $this->get(route('ai.index', ['conversation' => $conversation]))->assertOk();
    $page->assertInertia(fn (Assert $page) => $page->where('pendingApproval.calls.0.arguments.email', 'invitee@example.test'));
    $message = $page->inertiaProps('pendingApproval.message_id');
    $decision = ['conversation_id' => $conversation, 'approval_message_id' => $message, 'decisions' => ['call_invite' => 'approve']];

    $this->postJson(route('ai.chat'), ['message' => 'yes', 'conversation_id' => $conversation])->assertConflict();
    $approved = $this->postJson(route('ai.chat'), $decision)->assertOk()->streamedContent();
    expect($approved)->toContain('tool_result', 'Invitation sent to invitee@example.test');
    $this->postJson(route('ai.chat'), $decision)->assertConflict();

    expect(FamilyInvitation::sole()->email)->toBe('invitee@example.test');
    Mail::assertQueued(FamilyInvitationMail::class, 1);
});

it('rejects expired and cross-family decisions without sending an invitation', function () {
    Mail::fake();
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([new ToolCall('call_invite', 'SendInvitation', [
        'delivery_method' => 'email',
        'email' => 'invitee@example.test',
        'role' => 'member',
        'category' => 'employed',
    ])]));

    $reply = $this->postJson(route('ai.chat'), ['message' => 'Prepare an invite.'])->assertOk();
    $reply->streamedContent();
    $conversation = $reply->baseResponse->headers->get('X-Conversation-Id');
    $message = $this->get(route('ai.index', ['conversation' => $conversation]))->inertiaProps('pendingApproval.message_id');
    $decision = ['conversation_id' => $conversation, 'approval_message_id' => $message, 'decisions' => ['call_invite' => 'approve']];

    $otherFamily = Family::factory()->create();
    $this->admin->ensureFamilyMembership($otherFamily, Role::Admin);
    $this->postJson(route('ai.chat', ['current_family' => $otherFamily->slug]), $decision)->assertNotFound();
    $this->travel(11)->minutes();
    $this->postJson(route('ai.chat', ['current_family' => $this->family->slug]), $decision)->assertGone();
    $this->assertDatabaseCount('family_invitations', 0);
    Mail::assertNothingQueued();
});

it('uses the normal workflow and its authorization for an approved family change', function () {
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([
        new ToolCall('call_category', 'ChangeFamilyWorkflow', [
            'operation' => 'create_category',
            'input' => '{"name":"Retired","monthly_amount":1500}',
        ]),
        'Category added.',
    ]));

    $reply = $this->postJson(route('ai.chat'), ['message' => 'Create a category.'])->assertOk();
    expect($reply->streamedContent())->toContain('tool_approval_request');
    $conversation = $reply->baseResponse->headers->get('X-Conversation-Id');
    $message = $this->get(route('ai.index', ['conversation' => $conversation]))->inertiaProps('pendingApproval.message_id');
    $approved = $this->postJson(route('ai.chat'), [
        'conversation_id' => $conversation,
        'approval_message_id' => $message,
        'decisions' => ['call_category' => 'approve'],
    ])->assertOk()->streamedContent();
    expect($approved)->toContain('tool_result', 'Category added.');

    expect($this->family->categories()->where('name', 'Retired')->sole()->monthly_amount)->toBe(1500);
});

it('provides a family scoped financial proposal on the existing screen and leaves submission to the user', function () {
    $draft = app(AiFamilyWorkflows::class)->prepareReview($this->admin, $this->family, 'reverse_payment', '{"payment_batch":123,"reason":"Duplicate receipt"}');

    $this->get($draft['review_url'])->assertOk()->assertInertia(fn (Assert $page) => $page
        ->component('Payments/Index')
        ->where('aiWorkflowReview.title', 'Reverse Payment')
        ->where('aiWorkflowReview.targets.payment_batch', 123)
        ->where('aiWorkflowReview.input.reason', 'Duplicate receipt'));

    $this->assertDatabaseCount('financial_reversals', 0);
    $this->travel(11)->minutes();
    $this->get($draft['review_url'])->assertOk()->assertInertia(fn (Assert $page) => $page
        ->where('aiWorkflowReview.problem', 'This proposal expired. Ask the assistant for a new one.'));
});

it('declines the proposal and checks the current role before an approval can send', function () {
    Mail::fake();
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([
        new ToolCall('call_invite', 'SendInvitation', [
            'delivery_method' => 'email',
            'email' => 'declined@example.test',
            'role' => 'member',
            'category' => 'employed',
        ]),
        'Invitation declined.',
    ]));

    $reply = $this->postJson(route('ai.chat'), ['message' => 'Prepare an invitation.'])->assertOk();
    $reply->streamedContent();
    $conversation = $reply->baseResponse->headers->get('X-Conversation-Id');
    $message = $this->get(route('ai.index', ['conversation' => $conversation]))->inertiaProps('pendingApproval.message_id');
    $decision = ['conversation_id' => $conversation, 'approval_message_id' => $message, 'decisions' => ['call_invite' => 'approve']];

    $membership = $this->admin->familyMemberships()->whereBelongsTo($this->family)->sole();
    $membership->update(['role' => Role::Member]);
    $this->postJson(route('ai.chat'), $decision)->assertForbidden();

    $membership->update(['role' => Role::Admin]);
    $decision['decisions']['call_invite'] = 'reject';
    expect($this->postJson(route('ai.chat'), $decision)->assertOk()->streamedContent())->toContain('"denied":true');
    $this->assertDatabaseCount('family_invitations', 0);
    Mail::assertNothingQueued();
});

it('submits a financial proposal through the existing authorized review screen', function () {
    $adjustment = FundAdjustment::factory()->recordedBy($this->admin)->create();
    $draft = app(AiFamilyWorkflows::class)->prepareReview(
        $this->admin, $this->family, 'reverse_adjustment',
        json_encode(['fund_adjustment' => $adjustment->id, 'reason' => 'Duplicate adjustment'], JSON_THROW_ON_ERROR),
    );
    $page = $this->get($draft['review_url'])->assertOk();
    $url = $page->inertiaProps('aiWorkflowReview.url');
    $input = $page->inertiaProps('aiWorkflowReview.input');
    throw_unless(is_string($url) && is_array($input), LogicException::class, 'The proposal form is missing.');

    expect($adjustment->refresh()->isReversed())->toBeFalse();
    $this->from($draft['review_url'])->post($url, $input)->assertSessionHasNoErrors();
    expect($adjustment->refresh()->isReversed())->toBeTrue();
});

it('reads the current family onboarding and links to the same source as the web page', function () {
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([
        new ToolCall('call_onboarding', 'query_family_workflow', ['operation' => 'onboarding', 'input' => '{}']),
        'Here is your setup progress.',
    ]));

    $this->get(route('family.onboarding'))->assertOk();
    $reply = $this->postJson(route('ai.chat'), ['message' => 'What is left in setup?'])->assertOk()->streamedContent();

    expect($reply)->toContain('tool_result', 'Invite or add a member', 'get-started');
});

it('continues a membership-owned conversation with its prior messages', function () {
    Ai::textProvider('openai')->useTextGateway(new FakeTextGateway([
        'The family has a contribution schedule.',
        'Contribution schedule',
        'The monthly due day is 28.',
    ]));
    $first = $this->postJson(route('ai.chat'), ['message' => 'Tell me about the schedule.'])->assertOk();
    $first->streamedContent();
    $conversation = $first->baseResponse->headers->get('X-Conversation-Id');
    expect($conversation)->not->toBeNull();

    $second = $this->postJson(route('ai.chat'), [
        'conversation_id' => $conversation,
        'message' => 'What is the due day?',
    ])->assertOk();
    $second->streamedContent();
    expect($second->baseResponse->headers->get('X-Conversation-Id'))->toBe($conversation);

    $this->get(route('ai.index', ['conversation' => $conversation]))->assertOk()
        ->assertInertia(fn (Assert $page) => $page->where('messages.0.content', 'Tell me about the schedule.')
            ->where('messages.2.content', 'What is the due day?'));
});

it('describes only the workflows permitted by the current family role and plan', function () {
    $this->seed(PlatformPlanSeeder::class);
    $member = User::factory()->member()->create(['family_id' => $this->family->id]);
    $otherFamily = Family::factory()->create();
    $read = new FamilyWorkflowQuery($member, $this->family, 'read');
    $financialReview = new FamilyWorkflowQuery($this->admin, $this->family, 'review');
    $change = new ChangeFamilyWorkflow($this->admin, $this->family, []);

    expect($read->name())->toBe('query_family_workflow')
        ->and($read->description())->toContain('my_contributions(')->not->toContain('onboarding(', 'monthly_report(')
        ->and($financialReview->name())->toBe('prepare_financial_review')
        ->and($financialReview->description())->toContain('reverse_expense(')->not->toContain('commit_bank_import(')
        ->and($change->description())->toContain('create_category(')->not->toContain('send_email_reminder(')
        ->and(app(AiFamilyWorkflows::class)->available($member, $otherFamily, 'read'))->toBe([]);

    $schema = new JsonSchemaTypeFactory;
    expect(array_keys($read->schema($schema)))->toBe(['operation', 'input'])
        ->and(array_keys($change->schema($schema)))->toBe(['operation', 'input']);
});

it('refuses invalid changes and requires approval before applying a valid change', function () {
    $tool = new ChangeFamilyWorkflow($this->admin, $this->family, []);
    $unknown = new Request(['operation' => 'unlisted', 'input' => '{}']);
    $wrongTarget = new Request(['operation' => 'cancel_invitation', 'input' => '{"invitation":"invalid"}']);
    $valid = new Request(['operation' => 'create_category', 'input' => '{"name":"Children","monthly_amount":500}']);

    expect($tool->shouldRequestApproval($unknown))->toBeNull()
        ->and($tool->handle($unknown))->toContain('Choose an available FamilyFunds action.')
        ->and($tool->shouldRequestApproval($wrongTarget))->toBeNull()
        ->and($tool->handle($wrongTarget))->toContain('Provide the exact invitation identifier.')
        ->and($tool->shouldRequestApproval($valid)?->reason)->toBe('Create Category')
        ->and($tool->handle($valid))->toContain('approval controls');
    $this->assertDatabaseMissing('family_categories', ['family_id' => $this->family->id, 'name' => 'Children']);

    $member = User::factory()->member()->create(['family_id' => $this->family->id]);
    $restrictedTool = new ChangeFamilyWorkflow($member, $this->family, []);
    expect($restrictedTool->shouldRequestApproval($valid))->toBeNull()
        ->and($restrictedTool->handle($valid))->toContain('unavailable for your family or permissions');
});

it('validates assistant queries and links users to the correct screen for guided actions', function () {
    $member = User::factory()->member()->create(['family_id' => $this->family->id]);
    $read = new FamilyWorkflowQuery($member, $this->family, 'read');
    $adminRead = new FamilyWorkflowQuery($this->admin, $this->family, 'read');
    expect($read->handle(new Request(['operation' => 'account_security', 'input' => '{}'])))->toContain('Continue on this FamilyFunds screen.')
        ->and($read->handle(new Request(['operation' => 'bank_details', 'input' => '{}'])))->toContain('unavailable for your family or permissions')
        ->and($read->handle(new Request(['operation' => 'managed_member', 'input' => '{}'])))->toContain('unavailable for your family or permissions')
        ->and(decodeToolResult($adminRead->handle(new Request(['operation' => 'bank_details', 'input' => '{}'])))['source_url'])->toBe(route('family.settings'))
        ->and(decodeToolResult($adminRead->handle(new Request(['operation' => 'billing', 'input' => '{}'])))['source_url'])->toBe(route('subscription.index'))
        ->and($adminRead->handle(new Request(['operation' => 'members', 'input' => 'not-json'])))->toContain('Use only the fields listed')
        ->and($adminRead->handle(new Request(['operation' => 'members', 'input' => '{"family_id":10}'])))->toContain('Use only the fields listed');
});

it('keeps financial proposals bound to the intended user and destination', function () {
    $noProposal = Illuminate\Http\Request::create(route('expense-requests.index'));
    expect(app(AiFamilyWorkflows::class)->review($this->admin, $this->family, $noProposal))->toBeNull();

    $tool = new FamilyWorkflowQuery($this->admin, $this->family, 'review');
    $result = decodeToolResult($tool->handle(new Request([
        'operation' => 'create_expense_request',
        'input' => '{"amount":1500,"description":"Shared groceries"}',
    ])));
    expect($result['status'])->toBe('confirmation_required');
    $url = $result['review_url'];
    throw_unless(is_string($url), LogicException::class, 'The proposal link is missing.');
    $this->get($url)->assertOk()->assertInertia(fn (Assert $page) => $page
        ->where('aiWorkflowReview.title', 'Create Expense Request')
        ->has('aiWorkflowReview.input.idempotency_key'));
    $query = parse_url($url, PHP_URL_QUERY);
    $this->get(route('payments.index').'?'.$query)->assertOk()->assertInertia(fn (Assert $page) => $page->where('aiWorkflowReview', null));
    $this->get(route('expense-requests.index', ['ai_review' => 'invalid']))
        ->assertOk()->assertInertia(fn (Assert $page) => $page->where('aiWorkflowReview.problem', 'This proposal is unavailable.'));

    $otherAdmin = User::factory()->admin()->create(['family_id' => $this->family->id]);
    $this->actingAs($otherAdmin)->get($url)->assertOk()->assertInertia(fn (Assert $page) => $page->where('aiWorkflowReview', null));
});

it('prepares expense decisions for review using the existing decision endpoint', function () {
    $requester = User::factory()->financialSecretary()->create(['family_id' => $this->family->id]);
    $expense = ExpenseRequest::factory()->create(['family_id' => $this->family->id, 'requested_by' => $requester->id]);
    $tool = new FamilyWorkflowQuery($this->admin, $this->family, 'review');
    $result = decodeToolResult($tool->handle(new Request([
        'operation' => 'decide_expense_request',
        'input' => json_encode(['expense_request' => $expense->id, 'decision' => 'approved'], JSON_THROW_ON_ERROR),
    ])));

    $url = $result['review_url'];
    throw_unless(is_string($url), LogicException::class, 'The proposal link is missing.');
    $this->get($url)->assertOk()->assertInertia(fn (Assert $page) => $page
        ->where('aiWorkflowReview.url', route('expense-requests.decide', $expense))
        ->where('aiWorkflowReview.input.decision', 'approved'));
    $this->assertDatabaseCount('expense_approvals', 0);
});

it('bounds family query responses and retains pagination and source information', function () {
    User::factory()->member()->count(21)->create(['family_id' => $this->family->id]);
    FamilyGoal::factory()->count(13)->create(['family_id' => $this->family->id, 'created_by' => $this->admin->id]);
    $this->get(route('family.onboarding'))->assertOk();
    $workflows = app(AiFamilyWorkflows::class);

    $members = $workflows->read($this->admin, $this->family, 'members', '{}');
    $goals = $workflows->read($this->admin, $this->family, 'goals', '{"page":2}');
    $subscription = $workflows->read($this->admin, $this->family, 'subscription', '{}');
    $goalPage = resultArray(resultArray($goals, 'data'), 'goals');
    expect(resultArray(resultArray($members, 'data'), 'members'))->toHaveCount(20)
        ->and($members['source_url'])->toBe(route('members.index'))
        ->and(resultArray($goalPage, 'data'))->toHaveCount(1)
        ->and($goalPage['total'])->toBe(13)
        ->and($goalPage['current_page'])->toBe(2)
        ->and($goals['source_url'])->toBe(route('family.goals.index', ['page' => 2]))
        ->and(resultArray($subscription, 'data')['subscription_status'])->toBe('free');
});

it('applies family changes through the existing workflow and exposes controller feedback', function () {
    $this->family->update(['bank_name' => 'Example Bank', 'account_number' => '1234567890', 'account_name' => 'Family account', 'bank_code' => '000']);
    $category = $this->family->categories()->where('slug', 'employed')->sole();
    $this->admin->familyMemberships()->whereBelongsTo($this->family)->update(['family_category_id' => $category->id]);
    $this->get(route('family.onboarding'))->assertOk();
    $workflows = app(AiFamilyWorkflows::class);

    $settings = $workflows->apply($this->admin, $this->family, 'update_family_details', '{"name":"New family name","currency":"NGN","due_day":27}');
    expect($settings['message'])->toBe('Family settings updated.')
        ->and($this->family->refresh()->account_number)->toBe('1234567890');
    $goal = $workflows->apply($this->admin, $this->family, 'create_goal', '{"name":"Education","measure":"net_savings","target_amount":20000,"starts_on":"2026-01-01","deadline":"2027-01-01"}');
    expect($goal['status'])->toBe('success')
        ->and($this->family->goals()->where('name', 'Education')->sole()->idempotency_key)->not->toBeNull();

    $result = $workflows->apply($this->admin, $this->family, 'delete_category', json_encode(['category' => $category->id], JSON_THROW_ON_ERROR));
    expect($result['error'])->toBe('Cannot delete a category that is referenced by member or contribution history.');

    $reply = $workflows->apply($this->admin, $this->family, 'reply_to_whatsapp', '{"phone":"2348012345678","body":"Thank you."}');
    expect($reply)->toBe([
        'error' => 'Check the FamilyFunds screen for the result.',
        'source_url' => route('inbox.whatsapp.index'),
    ]);
});

it('preserves contribution policy checks on assistant reads', function () {
    $member = User::factory()->member()->create(['family_id' => $this->family->id]);
    $otherMember = User::factory()->member()->create(['family_id' => $this->family->id]);
    $contribution = Contribution::factory()->forUser($otherMember)->create();
    $this->actingAs($member)->get(route('contributions.my'))->assertOk();
    $tool = new FamilyWorkflowQuery($member, $this->family, 'read');

    expect($tool->handle(new Request([
        'operation' => 'contribution',
        'input' => json_encode(['contribution' => $contribution->id], JSON_THROW_ON_ERROR),
    ])))->toContain('unavailable for your family or permissions');
});

it('returns reminder IDs and status to officers while withholding delivery history from members', function () {
    $member = User::factory()->member()->employed()->create(['family_id' => $this->family->id]);
    $contribution = Contribution::factory()->forUser($member)->currentMonth()->create();
    $delivery = ContributionReminderDelivery::factory()->create([
        'contribution_id' => $contribution->id,
        'channel' => 'mail',
        'status' => 'failed',
    ]);
    $input = json_encode(['contribution' => $contribution->id], JSON_THROW_ON_ERROR);
    $source = route('contributions.show', $contribution);
    $workflows = app(AiFamilyWorkflows::class);

    $this->get($source)->assertOk();
    $officerResult = $workflows->read($this->admin, $this->family, 'contribution', $input);
    $deliveries = resultArray(resultArray($officerResult, 'data'), 'reminder_deliveries');
    $first = resultArray($deliveries, 0);
    expect($first['id'])->toBe($delivery->id)
        ->and($first['status'])->toBe('unconfirmed')
        ->and($first['can_retry'])->toBeTrue()
        ->and($officerResult['source_url'])->toBe($source);

    $this->actingAs($member)->get($source)->assertOk();
    $memberResult = $workflows->read($member, $this->family, 'contribution', $input);
    expect(resultArray(resultArray($memberResult, 'data'), 'reminder_deliveries'))->toBe([]);
});

it('keeps the latest messages in chronological order when an assistant thread read is bounded', function () {
    $phone = '2348012345678';
    for ($number = 1; $number <= 25; $number++) {
        WhatsAppMessage::factory()->inbound()->create([
            'family_id' => $this->family->id,
            'from' => $phone,
            'created_at' => now()->subMinutes(25 - $number),
            'body' => "Message {$number}",
        ]);
    }
    $source = route('inbox.whatsapp.show', ['phone' => $phone]);
    $this->get($source)->assertOk();
    $workflows = app(AiFamilyWorkflows::class);
    $result = $workflows->read($this->admin, $this->family, 'whatsapp_thread', json_encode(['phone' => $phone], JSON_THROW_ON_ERROR));
    $messages = resultArray(resultArray($result, 'data'), 'messages');

    expect(array_column($messages, 'body'))->toBe(array_map(fn (int $number): string => "Message {$number}", range(6, 25)))
        ->and($result['source_url'])->toBe($source)
        ->and($workflows->available($this->admin, $this->family, 'read')['whatsapp_thread'])->toBe(['phone']);
});

it('preserves full contribution register pages and accepts the register date filters', function () {
    $members = User::factory()->member()->employed()->count(26)->create(['family_id' => $this->family->id]);
    foreach ($members as $member) {
        Contribution::factory()->forUser($member)->currentMonth()->create(['due_date' => now()->startOfMonth()]);
    }
    $this->get(route('contributions.index'))->assertOk();
    $workflows = app(AiFamilyWorkflows::class);
    $filters = ['date_from' => now()->startOfMonth()->toDateString(), 'date_to' => now()->endOfMonth()->toDateString()];
    $first = $workflows->read($this->admin, $this->family, 'contributions', json_encode($filters, JSON_THROW_ON_ERROR));
    $second = $workflows->read($this->admin, $this->family, 'contributions', json_encode([...$filters, 'page' => 2], JSON_THROW_ON_ERROR));
    $firstPage = resultArray(resultArray($first, 'data'), 'contributions');
    $secondPage = resultArray(resultArray($second, 'data'), 'contributions');

    expect(resultArray($firstPage, 'data'))->toHaveCount(25)
        ->and(resultArray($secondPage, 'data'))->toHaveCount(1)
        ->and($secondPage['total'])->toBe(26)
        ->and($secondPage['current_page'])->toBe(2);
});
