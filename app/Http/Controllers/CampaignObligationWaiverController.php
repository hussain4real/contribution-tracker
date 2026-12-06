<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Actions\Campaigns\WaiveCampaignObligation;
use App\Http\Requests\WaiveCampaignObligationRequest;
use App\Models\CampaignObligation;
use Illuminate\Http\RedirectResponse;

class CampaignObligationWaiverController extends Controller
{
    public function store(
        WaiveCampaignObligationRequest $request,
        CampaignObligation $campaignObligation,
        WaiveCampaignObligation $waiveAction,
    ): RedirectResponse {
        $campaign = $campaignObligation->campaign;
        $this->authorize('waive', $campaign);

        $waiveAction->handle(
            obligation: $campaignObligation,
            actor: $this->authUser(),
            amount: $request->integer('amount'),
            reason: $request->string('reason')->toString(),
        );

        return back()->with('success', 'Obligation waiver recorded.');
    }
}
