<?php

declare(strict_types=1);

namespace App\Http\Controllers;

use App\Enums\FamilyPermission;
use App\Enums\ReportType;
use App\Http\Requests\GenerateReportRequest;
use App\Models\Family;
use App\Models\FamilyMembership;
use App\Services\BranchScope;
use App\Services\ReportArtifactService;
use Illuminate\Support\Facades\Storage;
use RuntimeException;
use Symfony\Component\HttpFoundation\StreamedResponse;

class ReportExportController extends Controller
{
    public function __invoke(
        GenerateReportRequest $request,
        ReportArtifactService $artifacts,
        BranchScope $branchScope,
    ): StreamedResponse {
        $user = $this->user($request);
        $family = $user->currentFamily ?? $user->family;
        abort_unless($family instanceof Family, 403);

        $type = $request->reportType();
        $isSelfStatement = $type === ReportType::MemberStatement
            && $request->integer('member_id') === $user->id;

        if (! $isSelfStatement) {
            abort_unless($user->hasFamilyPermission(FamilyPermission::ExportsDownload, $family), 403);
        }

        $filters = $request->filters();

        if (! $isSelfStatement) {
            $requestedBranchId = is_numeric($filters['branch_id'] ?? null) ? (int) $filters['branch_id'] : null;
            $branchIds = $branchScope->resolveForRequest($user, $family, $requestedBranchId, forCrossBranchReport: true);

            if ($branchIds !== null) {
                $filters['branch_ids'] = $branchIds;
            }

            if (is_numeric($filters['member_id'] ?? null)) {
                $targetMembership = FamilyMembership::query()
                    ->where('family_id', $family->id)
                    ->where('user_id', (int) $filters['member_id'])
                    ->first();

                if ($targetMembership instanceof FamilyMembership) {
                    $branchScope->ensureBranchAccessible(
                        $user,
                        $family,
                        $targetMembership->primary_branch_id,
                        forCrossBranchReport: true,
                    );
                }
            }
        }

        $artifact = $artifacts->generate(
            $family,
            $type,
            $request->reportFormat(),
            $filters,
            $user,
        );

        return response()->streamDownload(function () use ($artifact): void {
            $stream = Storage::disk($artifact->disk)->readStream($artifact->path);
            throw_unless(is_resource($stream), RuntimeException::class, 'The report artifact is unavailable.');
            fpassthru($stream);
            fclose($stream);
        }, $artifact->filename, ['Content-Type' => $artifact->mime_type]);
    }
}
