<?php

declare(strict_types=1);

namespace App\Console\Commands;

use App\Enums\AutopayStatus;
use App\Jobs\ProcessAutopayCharge;
use App\Models\AutopayMandate;
use Illuminate\Console\Attributes\Description;
use Illuminate\Console\Attributes\Signature;
use Illuminate\Console\Command;

#[Signature('autopay:dispatch-charges')]
#[Description('Dispatch due Paystack autopay charge jobs for active mandates')]
class DispatchAutopayCharges extends Command
{
    public function handle(): int
    {
        $now = now('UTC');

        AutopayMandate::query()
            ->where('status', AutopayStatus::Active)
            ->where(function ($query) use ($now): void {
                $query->whereNull('next_attempt_at')
                    ->orWhere('next_attempt_at', '<=', $now);
            })
            ->chunkById(100, function ($mandates): void {
                foreach ($mandates as $mandate) {
                    ProcessAutopayCharge::dispatch($mandate->family_id, $mandate->id);
                }
            });

        return self::SUCCESS;
    }
}
