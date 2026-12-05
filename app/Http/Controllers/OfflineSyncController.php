<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\OfflineMutationType;
use App\Http\Requests\OfflineSyncRequest;
use App\Models\Family;
use App\Services\OfflineSyncService;
use Illuminate\Http\JsonResponse;

class OfflineSyncController extends Controller
{
    public function __invoke(OfflineSyncRequest $request, OfflineSyncService $service): JsonResponse
    {
        $user = $this->user($request);
        $family = $user->currentFamily ?? $user->family;

        abort_unless($family instanceof Family, 403);

        /** @var array<string, mixed> $payload */
        $payload = $request->input('payload', []);

        $result = $service->sync(
            user: $user,
            family: $family,
            clientRequestId: $request->string('client_request_id')->toString(),
            type: OfflineMutationType::from($request->string('type')->toString()),
            payload: $payload,
        );

        return response()->json($result['body'], $result['http_status']);
    }
}
