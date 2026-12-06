<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('campaign_obligation_waivers', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->foreignId('campaign_obligation_id')->constrained('campaign_obligations')->cascadeOnDelete();
            $table->unsignedBigInteger('amount');
            $table->text('reason');
            $table->foreignId('waived_by')->nullable()->constrained('users')->nullOnDelete();
            $table->uuid('request_id');
            $table->timestamps();

            $table->index(['family_id', 'campaign_obligation_id']);
        });

        Schema::create('campaign_payment_allocations', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->foreignId('campaign_id')->constrained('campaigns')->cascadeOnDelete();
            $table->foreignId('campaign_obligation_id')->constrained('campaign_obligations')->cascadeOnDelete();
            $table->foreignId('payment_batch_id')->constrained('payment_batches')->cascadeOnDelete();
            $table->unsignedBigInteger('amount');
            $table->date('paid_at');
            $table->foreignId('recorded_by')->nullable()->constrained('users')->nullOnDelete();
            $table->text('notes')->nullable();
            $table->timestamps();

            $table->index(['family_id', 'campaign_id', 'paid_at']);
            $table->index(['payment_batch_id']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('campaign_payment_allocations');
        Schema::dropIfExists('campaign_obligation_waivers');
    }
};
