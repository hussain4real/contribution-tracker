<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('payment_disputes', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained('families')->cascadeOnDelete();
            $table->foreignId('family_membership_id')->constrained('family_members')->cascadeOnDelete();
            $table->foreignId('opened_by')->constrained('users')->cascadeOnDelete();
            $table->string('disputable_type');
            $table->unsignedBigInteger('disputable_id');
            $table->string('subject', 160);
            $table->text('description');
            $table->string('status')->default('open');
            $table->text('resolution_note')->nullable();
            $table->foreignId('resolved_by')->nullable()->constrained('users')->nullOnDelete();
            $table->timestamp('resolved_at')->nullable();
            $table->timestamps();

            $table->index(['family_id', 'status', 'created_at']);
            $table->index(['family_id', 'opened_by']);
        });

        Schema::create('payment_dispute_messages', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('payment_dispute_id')->constrained('payment_disputes')->cascadeOnDelete();
            $table->foreignId('family_id')->constrained('families')->cascadeOnDelete();
            $table->foreignId('author_id')->constrained('users')->cascadeOnDelete();
            $table->text('body');
            $table->timestamps();

            $table->index(['payment_dispute_id', 'created_at']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('payment_dispute_messages');
        Schema::dropIfExists('payment_disputes');
    }
};
