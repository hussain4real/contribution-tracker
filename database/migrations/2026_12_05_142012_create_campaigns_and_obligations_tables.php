<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('campaigns', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->foreignId('created_by')->nullable()->constrained('users')->nullOnDelete();
            $table->string('name');
            $table->text('description')->nullable();
            $table->string('status')->default('draft');
            $table->string('schedule_type')->default('one_time');
            $table->unsignedBigInteger('target_amount')->nullable();
            $table->unsignedBigInteger('amount_per_obligation');
            $table->unsignedSmallInteger('installment_count')->default(1);
            $table->string('installment_interval')->nullable();
            $table->date('starts_on');
            $table->date('due_date');
            $table->string('assignment_scope')->default('all_members');
            $table->json('assignment_config')->nullable();
            $table->timestamp('activated_at')->nullable();
            $table->timestamp('closed_at')->nullable();
            $table->timestamp('cancelled_at')->nullable();
            $table->text('cancellation_reason')->nullable();
            $table->string('idempotency_key', 64);
            $table->timestamps();

            $table->unique(['family_id', 'idempotency_key']);
            $table->index(['family_id', 'status']);
        });

        Schema::create('campaign_obligations', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->foreignId('campaign_id')->constrained('campaigns')->cascadeOnDelete();
            $table->unsignedSmallInteger('installment_number')->default(1);
            $table->foreignId('family_membership_id')->nullable()->constrained('family_members')->nullOnDelete();
            $table->foreignId('household_id')->nullable()->constrained('households')->nullOnDelete();
            $table->string('subject_type');
            $table->string('subject_name');
            $table->unsignedBigInteger('expected_amount');
            $table->date('due_date');
            $table->string('materialization_key');
            $table->timestamps();

            $table->unique(['campaign_id', 'materialization_key']);
            $table->index(['family_id', 'campaign_id', 'due_date']);
            $table->index(['family_id', 'family_membership_id']);
            $table->index(['family_id', 'household_id']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('campaign_obligations');
        Schema::dropIfExists('campaigns');
    }
};
