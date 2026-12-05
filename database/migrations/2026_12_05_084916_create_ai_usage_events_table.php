<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    /**
     * Run the migrations.
     */
    public function up(): void
    {
        Schema::create('ai_usage_events', function (Blueprint $table): void {
            $table->char('id', 64)->primary();
            $table->foreignId('user_id')->nullable()->constrained()->nullOnDelete();
            $table->foreignId('family_id')->nullable()->constrained()->cascadeOnDelete();
            $table->timestamp('occurred_at')->index();
            $table->string('kind', 24);
            $table->boolean('failed')->default(false);
            $table->string('provider')->nullable();
            $table->string('model')->nullable();
            $table->string('tool')->nullable();
            $table->unsignedBigInteger('input_tokens')->default(0);
            $table->unsignedBigInteger('output_tokens')->default(0);
            $table->unsignedBigInteger('cache_read_input_tokens')->nullable();
            $table->unsignedBigInteger('cache_write_input_tokens')->nullable();
            $table->unsignedBigInteger('reasoning_tokens')->nullable();
            $table->unsignedBigInteger('audio_milliseconds')->nullable();
            $table->unsignedBigInteger('latency_milliseconds')->nullable();
            $table->unsignedBigInteger('estimated_nano_usd')->nullable();
            $table->index(['family_id', 'occurred_at']);
            $table->index(['user_id', 'occurred_at']);
        });
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        Schema::dropIfExists('ai_usage_events');
    }
};
