<?php

declare(strict_types=1);

namespace App\Filament\Resources\Families\Pages;

use App\Filament\Resources\Families\FamilyResource;
use App\Models\Family;
use App\Models\PlatformPlan;
use App\Support\AuditEventRecorder;
use Filament\Actions\Action;
use Filament\Forms\Components\Select;
use Filament\Forms\Components\Textarea;
use Filament\Notifications\Notification;
use Filament\Resources\Pages\ViewRecord;
use Illuminate\Support\Facades\DB;

class ViewFamily extends ViewRecord
{
    protected static string $resource = FamilyResource::class;

    protected function getHeaderActions(): array
    {
        return [
            Action::make('changePlan')
                ->label('Change plan')
                ->authorize(fn (): bool => auth()->user()?->isSuperAdmin() === true)
                ->modalDescription('Update access immediately without collecting payment. Existing Paystack billing continues separately.')
                ->modalSubmitActionLabel('Save plan')
                ->fillForm(fn (Family $record): array => ['plan' => $record->platform_plan_override_id ?? 'subscription'])
                ->schema([
                    Select::make('plan')
                        ->label('Family access')
                        ->options(fn (): array => ['subscription' => 'Use subscription or trial']
                            + PlatformPlan::query()->where('is_active', true)->orderBy('sort_order')->pluck('name', 'id')->all())
                        ->required(),
                ])
                ->action(function (array $data, Family $record, AuditEventRecorder $audit): void {
                    DB::transaction(function () use ($data, $record, $audit): void {
                        $family = Family::query()->lockForUpdate()->findOrFail($record->id);
                        $previousPlan = $family->platform_plan_override_id;
                        $plan = $data['plan'] === 'subscription' ? null : PlatformPlan::query()
                            ->whereKey($data['plan'])->where('is_active', true)->lockForUpdate()->firstOrFail();

                        if ($previousPlan === $plan?->id) {
                            return;
                        }

                        $family->platformPlanOverride()->associate($plan);
                        $family->save();
                        $audit->record($family, 'family.plan_override_changed', $family->id,
                            before: ['platform_plan_override_id' => $previousPlan],
                            after: ['platform_plan_override_id' => $plan?->id]);
                    });

                    $record->refresh();
                    Notification::make()->success()->title('Family plan updated.')->send();
                }),
            Action::make('suspend')
                ->label('Suspend family')
                ->color('danger')
                ->requiresConfirmation()
                ->visible(fn (Family $record): bool => ! $record->isSuspended())
                ->action(function (Family $record): void {
                    $record->update(['suspended_at' => now()]);

                    Notification::make()
                        ->success()
                        ->title("Family \"{$record->name}\" has been suspended.")
                        ->send();
                }),
            Action::make('unsuspend')
                ->label('Unsuspend family')
                ->color('success')
                ->requiresConfirmation()
                ->visible(fn (Family $record): bool => $record->isSuspended())
                ->action(function (Family $record): void {
                    $record->update(['suspended_at' => null]);

                    Notification::make()
                        ->success()
                        ->title("Family \"{$record->name}\" has been unsuspended.")
                        ->send();
                }),
            Action::make('placeLegalHold')
                ->label('Place legal hold')
                ->color('warning')
                ->schema([
                    Textarea::make('reason')
                        ->label('Reason for legal hold')
                        ->required()
                        ->maxLength(1000),
                ])
                ->visible(fn (Family $record): bool => $record->isArchived() && ! $record->isOnLegalHold())
                ->action(function (array $data, Family $record): void {
                    $record->update([
                        'legal_hold_at' => now(),
                        'legal_hold_by' => auth()->id(),
                        'legal_hold_reason' => $data['reason'],
                    ]);

                    Notification::make()
                        ->success()
                        ->title("Legal hold placed on \"{$record->name}\".")
                        ->send();
                }),
            Action::make('releaseLegalHold')
                ->label('Release legal hold')
                ->color('success')
                ->requiresConfirmation()
                ->visible(fn (Family $record): bool => $record->isOnLegalHold())
                ->action(function (Family $record): void {
                    $record->update([
                        'legal_hold_at' => null,
                        'legal_hold_by' => null,
                        'legal_hold_reason' => null,
                    ]);

                    Notification::make()
                        ->success()
                        ->title("Legal hold released from \"{$record->name}\".")
                        ->send();
                }),
        ];
    }
}
