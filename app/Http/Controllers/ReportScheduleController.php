<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\ReportFormat;
use App\Enums\ReportScheduleFrequency;
use App\Enums\ReportType;
use App\Http\Requests\StoreReportScheduleRequest;
use App\Models\Family;
use App\Models\ReportSchedule;
use App\Services\BranchScope;
use Carbon\CarbonImmutable;
use Illuminate\Http\RedirectResponse;
use Illuminate\Http\Request;

class ReportScheduleController extends Controller
{
    public function store(StoreReportScheduleRequest $request, BranchScope $branchScope): RedirectResponse
    {
        $user = $this->user($request);
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        $validated = $request->validated();
        $timezone = $request->string('timezone')->toString();
        $nextRunAt = CarbonImmutable::parse($request->string('next_run_at')->toString(), $timezone)->utc();
        $filters = is_array($validated['filters']) ? $validated['filters'] : [];
        $requestedBranchId = $request->filled('branch_id')
            ? $request->integer('branch_id')
            : (is_numeric($filters['branch_id'] ?? null) ? (int) $filters['branch_id'] : null);

        $branchId = null;

        if ($family->branches_enabled) {
            $branchIds = $branchScope->resolveForRequest($user, $family, $requestedBranchId, forCrossBranchReport: true);

            if ($requestedBranchId !== null) {
                $branchId = $requestedBranchId;
            } elseif ($branchIds !== null) {
                $branchId = $branchIds[0] ?? $branchScope->resolveWriteBranchId($user, $family);
            }

            if ($branchId !== null) {
                $filters['branch_id'] = $branchId;
            }
        }

        $family->reportSchedules()->create([
            'branch_id' => $branchId,
            'created_by' => $user->id,
            'name' => is_string($validated['name']) ? $validated['name'] : '',
            'report_type' => ReportType::from(is_string($validated['report_type']) ? $validated['report_type'] : ''),
            'format' => ReportFormat::from(is_string($validated['format']) ? $validated['format'] : ''),
            'filters' => $filters,
            'channels' => is_array($validated['channels']) ? array_values(array_filter($validated['channels'], 'is_string')) : [],
            'recipients' => is_array($validated['recipients']) ? array_values(array_filter($validated['recipients'], 'is_string')) : [],
            'frequency' => ReportScheduleFrequency::from(is_string($validated['frequency']) ? $validated['frequency'] : ''),
            'timezone' => $timezone,
            'next_run_at' => $nextRunAt,
            'is_active' => true,
        ]);

        return back()->with('success', 'Report schedule created.');
    }

    public function destroy(Request $request, ReportSchedule $reportSchedule): RedirectResponse
    {
        $this->authorize('delete', $reportSchedule);
        $reportSchedule->delete();

        return back()->with('success', 'Report schedule removed.');
    }
}
