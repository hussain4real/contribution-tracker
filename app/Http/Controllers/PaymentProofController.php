<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Actions\Payments\ApprovePaymentProof;
use App\Actions\Payments\RejectPaymentProof;
use App\Enums\CampaignStatus;
use App\Enums\PaymentMethod;
use App\Http\Requests\RejectPaymentProofRequest;
use App\Http\Requests\StorePaymentProofRequest;
use App\Models\CampaignObligation;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Models\PaymentProof;
use App\Services\FamilyEntitlements;
use App\Support\AuditEventRecorder;
use App\Support\PlatformPlanCatalog;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\UploadedFile;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Illuminate\Validation\ValidationException;
use Inertia\Inertia;
use Inertia\Response;
use Symfony\Component\HttpFoundation\StreamedResponse;

class PaymentProofController extends Controller
{
    public function index(FamilyEntitlements $entitlements): Response
    {
        $this->authorize('viewAny', PaymentProof::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $canReview = $user->canRecordPayments();
        $membership = $user->membershipForFamily($family);

        $proofs = PaymentProof::query()
            ->where('family_id', $family->id)
            ->where('ready', true)
            ->when(! $canReview, fn ($query) => $query->where('submitted_by', $user->id))
            ->with(['submitter:id,name', 'reviewer:id,name', 'campaignObligation.campaign:id,name', 'paymentBatch:id,receipt_number'])
            ->latest('id')
            ->limit(100)
            ->get()
            ->map(fn (PaymentProof $proof): array => [
                'id' => $proof->id,
                'target_type' => $proof->target_type,
                'target_label' => $proof->campaignObligation !== null
                    ? "{$proof->campaignObligation->campaign->name} (#{$proof->campaignObligation->installment_number})"
                    : 'Monthly contributions',
                'submitted_by_name' => $proof->submitter->name ?? 'Member',
                'amount' => $proof->amount,
                'paid_at' => $proof->paid_at->toDateString(),
                'method_label' => $proof->method->label(),
                'reference' => $proof->reference,
                'notes' => $proof->notes,
                'filename' => $proof->filename,
                'mime_type' => $proof->mime_type,
                'status' => $proof->status->value,
                'status_label' => $proof->status->label(),
                'reviewed_by_name' => $proof->reviewer?->name,
                'reviewed_at' => $proof->reviewed_at?->toDateString(),
                'rejection_reason' => $proof->rejection_reason,
                'payment_batch_id' => $proof->payment_batch_id,
                'receipt_number' => $proof->paymentBatch?->receipt_number,
                'created_at' => $proof->created_at?->toDateString(),
            ])
            ->values()
            ->all();

        $campaignObligations = [];
        if ($entitlements->allows($family, PlatformPlanCatalog::Campaigns) && $membership instanceof FamilyMembership) {
            $householdId = $membership->householdMembership?->household_id;
            $campaignObligations = CampaignObligation::query()
                ->where('family_id', $family->id)
                ->whereHas('campaign', fn ($q) => $q->where('status', CampaignStatus::Active))
                ->where(function ($query) use ($membership, $householdId): void {
                    $query->where('family_membership_id', $membership->id);
                    if ($householdId !== null) {
                        $query->orWhere('household_id', $householdId);
                    }
                })
                ->with(['campaign:id,name', 'allocations.batch.reversal', 'waivers'])
                ->orderBy('due_date')
                ->get()
                ->map(function (CampaignObligation $obligation): ?array {
                    $remaining = $obligation->remainingAmount();
                    if ($remaining <= 0) {
                        return null;
                    }

                    return [
                        'id' => $obligation->id,
                        'label' => "{$obligation->campaign->name} — {$obligation->subject_name} (#{$obligation->installment_number})",
                        'remaining_amount' => $remaining,
                    ];
                })
                ->filter()
                ->values()
                ->all();
        }

        return Inertia::render('Payments/Proofs', [
            'proofs' => $proofs,
            'can_review' => $canReview,
            'payment_methods' => array_map(fn (PaymentMethod $method): array => [
                'value' => $method->value,
                'label' => $method->label(),
            ], [PaymentMethod::BankTransfer, PaymentMethod::Cash, PaymentMethod::Other]),
            'campaign_obligations' => $campaignObligations,
            'idempotencyKey' => (string) Str::uuid(),
        ]);
    }

    public function store(StorePaymentProofRequest $request, FamilyEntitlements $entitlements): RedirectResponse
    {
        $this->authorize('create', PaymentProof::class);

        $user = $this->authUser();
        $family = $this->currentFamily();
        $membership = $user->membershipForFamily($family);
        abort_unless($membership instanceof FamilyMembership, 403);

        $file = $request->file('document');
        abort_unless($file instanceof UploadedFile, 422);

        $targetType = $request->string('target_type')->toString();
        $obligationId = $request->filled('campaign_obligation_id')
            ? $request->integer('campaign_obligation_id')
            : null;

        if ($targetType === 'campaign_obligation') {
            abort_unless($entitlements->allows($family, PlatformPlanCatalog::Campaigns), 403);

            $obligation = CampaignObligation::query()
                ->where('family_id', $family->id)
                ->with('campaign')
                ->findOrFail((int) $obligationId);

            if ($obligation->campaign->status !== CampaignStatus::Active) {
                throw ValidationException::withMessages([
                    'campaign_obligation_id' => 'Proofs can only be submitted for active campaigns.',
                ]);
            }

            $householdId = $membership->householdMembership?->household_id;
            $ownsObligation = $obligation->family_membership_id === $membership->id
                || ($householdId !== null && $obligation->household_id === $householdId);

            abort_unless($ownsObligation, 403);
        } else {
            $obligationId = null;
        }

        $bytes = $file->getContent();
        $hash = hash('sha256', $bytes);
        $mime = (new \finfo(FILEINFO_MIME_TYPE))->buffer($bytes);
        $extension = match ($mime) {
            'application/pdf' => 'pdf',
            'image/png' => 'png',
            'image/jpeg' => 'jpg',
            default => throw ValidationException::withMessages([
                'document' => 'Choose a PDF, JPG or PNG file whose contents match its extension.',
            ]),
        };

        $allowedExtensions = $extension === 'jpg' ? ['jpg', 'jpeg'] : [$extension];
        if (! in_array(strtolower($file->getClientOriginalExtension()), $allowedExtensions, true)) {
            throw ValidationException::withMessages([
                'document' => 'The filename extension must match the uploaded file contents.',
            ]);
        }

        $filename = preg_replace('/[[:cntrl:]]/', '', basename(str_replace('\\', '/', $file->getClientOriginalName()))) ?: 'proof.'.$extension;
        $idempotencyKey = $request->string('idempotency_key')->toString();

        $proof = DB::transaction(function () use (
            $request,
            $user,
            $family,
            $membership,
            $targetType,
            $obligationId,
            $file,
            $hash,
            $mime,
            $extension,
            $filename,
            $idempotencyKey,
        ): PaymentProof {
            Family::query()->lockForUpdate()->findOrFail($family->id);

            $existing = PaymentProof::query()
                ->where('family_id', $family->id)
                ->where('idempotency_key', $idempotencyKey)
                ->first();

            if ($existing instanceof PaymentProof) {
                if ($existing->sha256 !== $hash || $existing->submitted_by !== $user->id) {
                    throw ValidationException::withMessages([
                        'idempotency_key' => 'This submission key was already used for another proof.',
                    ]);
                }

                return $existing;
            }

            return PaymentProof::query()->create([
                'family_id' => $family->id,
                'family_membership_id' => $membership->id,
                'submitted_by' => $user->id,
                'target_type' => $targetType,
                'campaign_obligation_id' => $obligationId,
                'amount' => $request->integer('amount'),
                'paid_at' => $request->string('paid_at')->toString(),
                'method' => PaymentMethod::from($request->string('method')->toString()),
                'reference' => $request->filled('reference') ? $request->string('reference')->toString() : null,
                'notes' => $request->filled('notes') ? $request->string('notes')->toString() : null,
                'disk' => 'local',
                'path' => 'payment-proofs/'.$family->id.'/'.Str::uuid().'.'.$extension,
                'filename' => Str::limit($filename, 200, ''),
                'mime_type' => $mime,
                'size' => $file->getSize(),
                'sha256' => $hash,
                'idempotency_key' => $idempotencyKey,
                'ready' => false,
            ]);
        });

        if (! $proof->ready) {
            if (! Storage::disk($proof->disk)->put($proof->path, $bytes, ['visibility' => 'private'])) {
                throw ValidationException::withMessages([
                    'document' => 'The proof file could not be stored. Please try again.',
                ]);
            }

            DB::transaction(function () use ($proof, $user): void {
                $lockedFamily = Family::query()->lockForUpdate()->find($proof->family_id);
                if (! $lockedFamily instanceof Family) {
                    Storage::disk($proof->disk)->delete($proof->path);
                    abort(404);
                }
                abort_if($lockedFamily->isArchived(), 403);

                $lockedProof = PaymentProof::query()->lockForUpdate()->findOrFail($proof->id);
                if (! $lockedProof->ready) {
                    $lockedProof->update(['ready' => true]);
                    app(AuditEventRecorder::class)->record(
                        $lockedProof,
                        'payment_proof.submitted',
                        $lockedProof->family_id,
                        $user->id,
                    );
                }
            });
        }

        return back()->with('success', 'Payment proof submitted for officer review.');
    }

    public function download(PaymentProof $paymentProof): StreamedResponse
    {
        $this->authorize('view', $paymentProof);
        abort_unless($paymentProof->ready, 404);

        $stream = Storage::disk($paymentProof->disk)->readStream($paymentProof->path);
        abort_unless(is_resource($stream), 404);

        return response()->streamDownload(function () use ($stream): void {
            try {
                fpassthru($stream);
            } finally {
                fclose($stream);
            }
        }, $paymentProof->filename, [
            'Content-Type' => 'application/octet-stream',
            'Cache-Control' => 'private, no-store',
            'X-Content-Type-Options' => 'nosniff',
        ]);
    }

    public function approve(PaymentProof $paymentProof, ApprovePaymentProof $approve): RedirectResponse
    {
        $this->authorize('review', $paymentProof);

        $batch = $approve->handle($paymentProof, $this->authUser());

        return back()->with('success', "Payment proof approved and Receipt #{$batch->receipt_number} issued.");
    }

    public function reject(
        RejectPaymentProofRequest $request,
        PaymentProof $paymentProof,
        RejectPaymentProof $reject,
    ): RedirectResponse {
        $this->authorize('review', $paymentProof);

        $reject->handle($paymentProof, $this->authUser(), $request->string('reason')->toString());

        return back()->with('success', 'Payment proof rejected.');
    }

    private function currentFamily(): Family
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        return $family;
    }
}
