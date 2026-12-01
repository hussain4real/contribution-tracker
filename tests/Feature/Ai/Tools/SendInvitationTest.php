<?php

declare(strict_types=1);

use App\Ai\Tools\SendInvitation;
use App\Enums\InvitationDeliveryMethod;
use App\Features\AiAssistant;
use App\Mail\FamilyInvitationMail;
use App\Models\Family;
use App\Models\FamilyCategory;
use App\Models\FamilyInvitation;
use App\Models\User;
use App\Services\WhatsAppService;
use Illuminate\Support\Facades\Mail;
use Illuminate\Support\Str;
use Laravel\Ai\Tools\Request;
use Laravel\Pennant\Feature;

beforeEach(function () {
    $this->family = Family::factory()->create();
    $this->admin = User::factory()->admin()->create(['family_id' => $this->family->id]);
    $this->financialSecretary = User::factory()->financialSecretary()->create(['family_id' => $this->family->id]);
    $this->member = User::factory()->member()->create(['family_id' => $this->family->id]);
    Feature::for([$this->admin, $this->financialSecretary])->activate(AiAssistant::class);
    $this->familyCategory = FamilyCategory::query()
        ->where('family_id', $this->family->id)
        ->where('slug', 'employed')
        ->firstOrFail();
});

test('admin can preview invitation sending', function () {
    $tool = new SendInvitation($this->admin);

    $approval = $tool->shouldRequestApproval(new Request([
        'email' => 'newmember@example.com',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ]));

    expect($approval?->reason)->toContain('newmember@example.com', 'Member');

    $this->assertDatabaseMissing('family_invitations', ['email' => 'newmember@example.com']);
});

test('an invitation must have a valid family, recipient and explicit approval', function () {
    Mail::fake();
    $payload = ['email' => 'pending@example.com', 'role' => 'member', 'category' => $this->familyCategory->slug];
    $request = new Request($payload, 'unapproved-invitation');
    $withoutFamily = new SendInvitation(User::factory()->create(['family_id' => null]));
    $tool = new SendInvitation($this->admin);

    expect($withoutFamily->shouldRequestApproval($request))->toBeNull()
        ->and($withoutFamily->handle($request))->toContain('not associated with a family')
        ->and($tool->shouldRequestApproval(new Request([...$payload, 'email' => 'invalid'])))->toBeNull()
        ->and($tool->handle($request))->toContain('approval controls');
    $this->assertDatabaseMissing('family_invitations', ['email' => $payload['email']]);
    Mail::assertNothingQueued();
});

test('a previously approved invitation cannot send after assistant access is disabled', function () {
    Mail::fake();
    Feature::for($this->admin)->deactivate(AiAssistant::class);
    $payload = ['email' => 'revoked@example.com', 'role' => 'member', 'category' => $this->familyCategory->slug];

    expect(executeApprovedInvitation($this->admin, $payload))->toContain('approval controls');
    $this->assertDatabaseMissing('family_invitations', ['email' => $payload['email']]);
    Mail::assertNothingQueued();
});

test('admin can execute invitation sending', function () {
    Mail::fake();

    $result = decodeToolResult(executeApprovedInvitation($this->admin, [
        'email' => 'newmember@example.com',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ]));

    expect($result['status'])->toBe('success')
        ->and($result['message'])->toContain('newmember@example.com');

    $this->assertDatabaseHas('family_invitations', [
        'family_id' => $this->family->id,
        'email' => 'newmember@example.com',
        'invited_by' => $this->admin->id,
    ]);

    Mail::assertQueued(FamilyInvitationMail::class);
});

test('admin can execute invitation sending over whatsapp', function () {
    $whatsapp = typedMock(WhatsAppService::class);
    $whatsapp->shouldReceive('sendInvitation')
        ->once()
        ->with(
            '+2348012345678',
            $this->family->name,
            'Member',
            Mockery::on(fn (string $url): bool => str_contains($url, '/invitations/')),
        )
        ->andReturn([
            'success' => true,
            'wa_message_id' => 'wamid.invitation',
            'error' => null,
        ]);

    $this->app->instance(WhatsAppService::class, $whatsapp);

    $result = decodeToolResult(executeApprovedInvitation($this->admin, [
        'delivery_method' => InvitationDeliveryMethod::WhatsApp->value,
        'whatsapp_phone' => '+2348012345678',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ]));

    expect($result['status'])->toBe('success')
        ->and($result['message'])->toContain('+2348012345678');

    $this->assertDatabaseHas('family_invitations', [
        'family_id' => $this->family->id,
        'delivery_method' => InvitationDeliveryMethod::WhatsApp->value,
        'whatsapp_phone' => '+2348012345678',
        'invited_by' => $this->admin->id,
    ]);
});

test('financial secretary can execute member invitation sending', function () {
    Mail::fake();

    $result = decodeToolResult(executeApprovedInvitation($this->financialSecretary, [
        'email' => 'newmember@example.com',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ]));

    expect($result['status'])->toBe('success')
        ->and($result['message'])->toContain('newmember@example.com');

    $this->assertDatabaseHas('family_invitations', [
        'family_id' => $this->family->id,
        'email' => 'newmember@example.com',
        'invited_by' => $this->financialSecretary->id,
    ]);

    Mail::assertQueued(FamilyInvitationMail::class);
});

test('financial secretary cannot invite privileged roles', function () {
    $tool = new SendInvitation($this->financialSecretary);

    $result = decodeToolResult($tool->handle(new Request([
        'email' => 'newadmin@example.com',
        'role' => 'admin',
        'category' => $this->familyCategory->slug,
        'confirmed' => true,
    ])));

    expect($result['error'])->toContain('Only family admins can invite admin or financial secretary roles');
});

test('member cannot send invitations', function () {
    $tool = new SendInvitation($this->member);

    $result = decodeToolResult($tool->handle(new Request([
        'email' => 'newmember@example.com',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('Only family admins and financial secretaries');

});

test('invitation rejects invalid email', function () {
    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'email' => 'not-an-email',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('valid email');
});

test('invitation rejects invalid delivery method', function () {
    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'delivery_method' => 'sms',
        'email' => 'test@example.com',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('delivery method');
});

test('invitation rejects invalid whatsapp phone', function () {
    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'delivery_method' => InvitationDeliveryMethod::WhatsApp->value,
        'whatsapp_phone' => '08012345678',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('valid WhatsApp number');
});

test('invitation execution requires whatsapp phone for whatsapp delivery', function () {
    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'delivery_method' => InvitationDeliveryMethod::WhatsApp->value,
        'role' => 'member',
        'category' => $this->familyCategory->slug,
        'confirmed' => true,
    ])));

    expect($result['error'])->toContain('Enter a WhatsApp number');
});

test('invitation requires a role', function () {
    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'email' => 'test@example.com',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('role field is required');
});

test('invitation rejects invalid role', function () {
    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'email' => 'test@example.com',
        'role' => 'superadmin',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('selected role');
});

test('invitation requires one of the current family contribution categories', function () {
    $tool = new SendInvitation($this->admin);

    $invalidResult = decodeToolResult($tool->handle(new Request([
        'email' => 'test@example.com',
        'role' => 'member',
        'category' => 'not-a-family-category',
    ])));
    $missingResult = decodeToolResult($tool->handle(new Request([
        'email' => 'other@example.com',
        'role' => 'member',
    ])));

    expect($invalidResult['error'])->toContain('family category id')
        ->and($invalidResult['available_categories'])->toHaveKey($this->familyCategory->slug)
        ->and($missingResult['error'])->toContain('family category id');
});

test('invitation rejects existing family member email', function () {
    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'email' => $this->member->email,
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('already a member');
});

test('invitation rejects existing family member whatsapp phone', function () {
    User::factory()->member()->withUnverifiedWhatsApp('+2348012345678')->create([
        'family_id' => $this->family->id,
    ]);

    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'delivery_method' => InvitationDeliveryMethod::WhatsApp->value,
        'whatsapp_phone' => '+2348012345678',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('WhatsApp number already belongs to a member');
});

test('invitation rejects duplicate pending invitation', function () {
    FamilyInvitation::factory()->create([
        'family_id' => $this->family->id,
        'email' => 'pending@example.com',
    ]);

    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'email' => 'pending@example.com',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('already pending');
});

test('invitation rejects duplicate pending whatsapp invitation', function () {
    FamilyInvitation::factory()->viaWhatsApp('+2348012345678')->create([
        'family_id' => $this->family->id,
    ]);

    $tool = new SendInvitation($this->admin);

    $result = decodeToolResult($tool->handle(new Request([
        'delivery_method' => InvitationDeliveryMethod::WhatsApp->value,
        'whatsapp_phone' => '+2348012345678',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ])));

    expect($result['error'])->toContain('already pending for this WhatsApp number');
});

test('invitation deletes whatsapp invite when sending fails', function () {
    $whatsapp = typedMock(WhatsAppService::class);
    $whatsapp->shouldReceive('sendInvitation')
        ->once()
        ->andReturn([
            'success' => false,
            'wa_message_id' => null,
            'error' => 'Invalid recipient',
        ]);

    $this->app->instance(WhatsAppService::class, $whatsapp);

    $result = decodeToolResult(executeApprovedInvitation($this->admin, [
        'delivery_method' => InvitationDeliveryMethod::WhatsApp->value,
        'whatsapp_phone' => '+2348012345678',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ]));

    expect($result['error'])->toContain('Could not send the WhatsApp invitation');
    expect(FamilyInvitation::where('whatsapp_phone', '+2348012345678')->exists())->toBeFalse();
});

test('invitation can be sent to email with expired invitation', function () {
    FamilyInvitation::factory()->expired()->create([
        'family_id' => $this->family->id,
        'email' => 'expired@example.com',
    ]);

    $tool = new SendInvitation($this->admin);

    $approval = $tool->shouldRequestApproval(new Request([
        'email' => 'expired@example.com',
        'role' => 'member',
        'category' => $this->familyCategory->slug,
    ]));

    expect($approval?->reason)->toContain('expired@example.com');

});

/** @param array<string, mixed> $arguments */
function executeApprovedInvitation(User $user, array $arguments): string
{
    ksort($arguments);
    $callId = (string) Str::uuid();
    $fingerprint = hash('sha256', 'SendInvitation|'.json_encode($arguments, JSON_THROW_ON_ERROR));

    return (new SendInvitation($user, [$callId => $fingerprint]))->handle(new Request($arguments, $callId));
}
