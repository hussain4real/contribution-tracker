<?php

declare(strict_types=1);

use App\Enums\Role;
use App\Features\AiAssistant;
use App\Mail\FamilyInvitationMail;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyInvitation;
use App\Models\FundAdjustment;
use App\Models\User;
use App\Services\AiFamilyWorkflows;
use Illuminate\Support\Facades\Mail;
use Inertia\Testing\AssertableInertia as Assert;
use Laravel\Ai\Ai;
use Laravel\Ai\Gateway\FakeTextGateway;
use Laravel\Ai\Responses\Data\ToolCall;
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
