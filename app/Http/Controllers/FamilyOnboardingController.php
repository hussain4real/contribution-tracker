<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Models\Family;
use App\Services\FamilyOnboarding;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;
use Illuminate\Validation\Rule;
use Illuminate\Validation\ValidationException;
use Inertia\Inertia;
use Inertia\Response;

class FamilyOnboardingController extends Controller
{
    public function index(FamilyOnboarding $onboarding): Response
    {
        return Inertia::render('Family/Onboarding', ['guide' => $onboarding->forFamily($this->adminFamily())]);
    }

    public function review(Request $request): RedirectResponse
    {
        $family = $this->adminFamily();
        $request->validate(['step' => ['required', Rule::in(['workspace', 'rules'])]]);
        $step = $request->string('step')->toString();

        if ($step === 'rules' && ! $family->categories()->exists()) {
            throw ValidationException::withMessages(['step' => 'Add a contribution category before marking the rules as reviewed.']);
        }

        $column = $step === 'workspace' ? 'details_reviewed_at' : 'contribution_rules_reviewed_at';
        $family->newQuery()->whereKey($family->id)->whereNull($column)->update([$column => now()]);

        return to_route('family.onboarding', ['current_family' => $family->slug])->with('success', 'Setup step marked as reviewed.');
    }

    private function adminFamily(): Family
    {
        $user = $this->authUser();
        $family = $user->currentFamily ?? $user->family;
        abort_unless($user->isAdmin() && $family instanceof Family, 403);

        return $family;
    }
}
