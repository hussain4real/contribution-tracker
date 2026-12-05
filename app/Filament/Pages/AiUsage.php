<?php

declare(strict_types=1);

namespace App\Filament\Pages;

use App\Models\User;
use App\Services\AiUsage as UsageReport;
use BackedEnum;
use Filament\Pages\Page;
use Filament\Support\Icons\Heroicon;
use Livewire\Attributes\Url;

class AiUsage extends Page
{
    protected static ?string $title = 'AI Usage';

    protected static string|BackedEnum|null $navigationIcon = Heroicon::OutlinedChartBar;

    protected static ?string $slug = 'ai-usage';

    protected string $view = 'filament.pages.ai-usage';

    #[Url]
    public int $days = 30;

    #[Url(as: 'by')]
    public string $breakdown = 'family';

    #[Url(as: 'family')]
    public ?int $familyId = null;

    #[Url(as: 'user')]
    public ?int $userId = null;

    public int $pageNumber = 1;

    public static function canAccess(): bool
    {
        $actor = auth()->user();

        return $actor instanceof User && $actor->isSuperAdmin();
    }

    public function updatedDays(): void
    {
        $this->pageNumber = 1;
    }

    public function showBreakdown(string $group): void
    {
        $this->breakdown = $group;
        $this->pageNumber = 1;
    }

    public function filterFamily(?int $familyId): void
    {
        $this->familyId = $familyId;
        $this->showBreakdown($familyId === null ? $this->breakdown : 'user');
    }

    public function filterUser(?int $userId): void
    {
        $this->userId = $userId;
        $this->showBreakdown($userId === null ? $this->breakdown : 'family');
    }

    public function changePage(int $offset): void
    {
        $this->pageNumber = max(1, min(10_000, $this->pageNumber + $offset));
    }

    protected function getViewData(): array
    {
        abort_unless(static::canAccess(), 403);
        $group = match ($this->breakdown) {
            'family', 'user', 'tool', 'model' => $this->breakdown,
            default => 'family',
        };
        $days = in_array($this->days, [7, 30, 90], true) ? $this->days : 30;

        return [
            'group' => $group,
            'report' => app(UsageReport::class)->report(
                now('UTC')->subDays($days)->toDateTimeString(),
                $this->familyId,
                $this->userId,
                $group,
                max(1, min(10_000, $this->pageNumber)),
            ),
        ];
    }

    public function cost(?int $nanoUsd): string
    {
        return match (true) {
            $nanoUsd === null => '—',
            $nanoUsd === 0 => '$0.00',
            $nanoUsd < 1000 => '< $0.000001',
            default => '$'.number_format($nanoUsd / 1_000_000_000, 6),
        };
    }
}
