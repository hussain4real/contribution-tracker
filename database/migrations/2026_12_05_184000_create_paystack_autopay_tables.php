<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('paystack_authorizations', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained('families')->cascadeOnDelete();
            $table->foreignId('family_membership_id')->constrained('family_members')->cascadeOnDelete();
            $table->foreignId('user_id')->constrained('users')->cascadeOnDelete();
            $table->text('authorization_code_encrypted');
            $table->string('authorization_email');
            $table->string('signature')->nullable();
            $table->string('card_type')->nullable();
            $table->string('last4', 4)->nullable();
            $table->string('exp_month', 2)->nullable();
            $table->string('exp_year', 4)->nullable();
            $table->string('bank')->nullable();
            $table->string('channel')->default('card');
            $table->boolean('reusable')->default(true);
            $table->timestamp('revoked_at')->nullable();
            $table->timestamp('last_used_at')->nullable();
            $table->timestamps();

            $table->index(['family_membership_id', 'revoked_at']);
            $table->index(['family_membership_id', 'signature']);
        });

        Schema::create('autopay_mandates', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained('families')->cascadeOnDelete();
            $table->foreignId('family_membership_id')->constrained('family_members')->cascadeOnDelete();
            $table->foreignId('user_id')->constrained('users')->cascadeOnDelete();
            $table->foreignId('paystack_authorization_id')->constrained('paystack_authorizations')->cascadeOnDelete();
            $table->string('status')->default('active');
            $table->string('amount_policy')->default('monthly_due');
            $table->unsignedBigInteger('fixed_amount')->nullable();
            $table->unsignedBigInteger('max_charge_amount');
            $table->unsignedTinyInteger('charge_day_of_month')->default(1);
            $table->timestamp('next_attempt_at')->nullable();
            $table->unsignedSmallInteger('consecutive_failures')->default(0);
            $table->string('consent_version')->default('v1');
            $table->timestamp('consented_at');
            $table->string('consent_ip', 45)->nullable();
            $table->string('consent_user_agent', 512)->nullable();
            $table->timestamp('paused_at')->nullable();
            $table->timestamp('cancelled_at')->nullable();
            $table->timestamps();

            $table->index(['status', 'next_attempt_at']);
            $table->index(['family_membership_id', 'status']);
        });

        Schema::create('autopay_consent_events', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('autopay_mandate_id')->constrained('autopay_mandates')->cascadeOnDelete();
            $table->foreignId('family_id')->constrained('families')->cascadeOnDelete();
            $table->foreignId('actor_id')->nullable()->constrained('users')->nullOnDelete();
            $table->string('event_type');
            $table->json('metadata')->nullable();
            $table->string('ip_address', 45)->nullable();
            $table->string('user_agent', 512)->nullable();
            $table->timestamps();

            $table->index(['autopay_mandate_id', 'created_at']);
        });

        Schema::create('autopay_attempts', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('autopay_mandate_id')->constrained('autopay_mandates')->cascadeOnDelete();
            $table->foreignId('family_id')->constrained('families')->cascadeOnDelete();
            $table->string('billing_period', 7);
            $table->unsignedTinyInteger('attempt_number');
            $table->string('reference')->unique();
            $table->unsignedBigInteger('amount');
            $table->unsignedBigInteger('gross_amount_kobo');
            $table->string('status')->default('queued');
            $table->foreignId('paystack_transaction_id')->nullable()->constrained('paystack_transactions')->nullOnDelete();
            $table->string('provider_status')->nullable();
            $table->string('challenge_url', 1024)->nullable();
            $table->string('failure_reason', 500)->nullable();
            $table->timestamp('attempted_at')->nullable();
            $table->timestamp('completed_at')->nullable();
            $table->timestamps();

            $table->index(['autopay_mandate_id', 'billing_period']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('autopay_attempts');
        Schema::dropIfExists('autopay_consent_events');
        Schema::dropIfExists('autopay_mandates');
        Schema::dropIfExists('paystack_authorizations');
    }
};
