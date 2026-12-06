<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\PaymentMethod;
use App\Http\Requests\RecordCampaignPaymentRequest;
use App\Models\CampaignObligation;
use App\Services\CampaignPaymentAllocationService;
use Illuminate\Http\RedirectResponse;

class CampaignPaymentController extends Controller
{
    public function store(
        RecordCampaignPaymentRequest $request,
        CampaignObligation $campaignObligation,
        CampaignPaymentAllocationService $allocator,
    ): RedirectResponse {
        $campaign = $campaignObligation->campaign;
        $this->authorize('recordPayment', $campaign);

        $allocator->record(
            obligation: $campaignObligation,
            amount: $request->integer('amount'),
            paidAt: $request->string('paid_at')->toString(),
            recordedBy: $this->authUser(),
            method: PaymentMethod::from($request->string('method')->toString()),
            reference: $request->filled('reference') ? $request->string('reference')->toString() : null,
            notes: $request->filled('notes') ? $request->string('notes')->toString() : null,
            idempotencyKey: $request->filled('idempotency_key') ? $request->string('idempotency_key')->toString() : null,
        );

        return back()->with('success', 'Campaign payment recorded and receipt issued.');
    }
}
