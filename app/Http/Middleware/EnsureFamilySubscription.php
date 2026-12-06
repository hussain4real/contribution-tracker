<?php

declare(strict_types=1);

namespace App\Http\Middleware;

use App\Models\User;
use App\Services\FamilyEntitlements;
use Closure;
use Illuminate\Http\Request;
use Symfony\Component\HttpFoundation\Response;

class EnsureFamilySubscription
{
    /**
     * Verify the authenticated user's family has an active subscription
     * or is on the free plan within limits.
     *
     * @param  Closure(Request): (Response)  $next
     */
    public function handle(
        Request $request,
        Closure $next,
        ?string $feature = null,
        ?string $planRequirement = null,
    ): Response {
        $user = $request->user();

        if (! $user instanceof User) {
            return $next($request);
        }

        $family = $user->currentFamily ?? $user->family;

        // No family means user is setting up — let them through
        if (! $family) {
            return $next($request);
        }

        $entitlements = app(FamilyEntitlements::class);
        $access = $entitlements->forFamily($family);
        if (! $access['configured']) {
            if ($feature !== null && $planRequirement === 'strict') {
                return $this->blocked($request, $family->slug, 'This feature is not available on your current plan. Please upgrade.');
            }

            return $next($request);
        }

        if ($request->routeIs('members.store', 'members.create', 'members.restore', 'family.invitations.store')
            && ($message = $entitlements->memberLimitError($family)) !== null) {
            return $this->blocked($request, $family->slug, $message);
        }

        if ($feature !== null && ! in_array($feature, $access['features'], true)) {
            return $this->blocked($request, $family->slug, 'This feature is not available on your current plan. Please upgrade.');
        }

        if ($access['inactive'] && ! $request->routeIs('subscription.*', 'family.settings', 'dashboard')) {
            return $this->blocked($request, $family->slug, $request->expectsJson()
                ? 'Your subscription is inactive. Please update your subscription.'
                : 'Your subscription is inactive. Please renew to continue.');
        }

        return $next($request);
    }

    private function blocked(Request $request, string $familySlug, string $message): Response
    {
        if ($request->expectsJson()) {
            return response()->json(['message' => $message], 403);
        }

        return redirect()->route('subscription.index', ['current_family' => $familySlug])->with('error', $message);
    }
}
