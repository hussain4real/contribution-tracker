<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::create('households', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->string('name');
            $table->foreignId('primary_payer_membership_id')->nullable()->constrained('family_members')->nullOnDelete();
            $table->timestamp('archived_at')->nullable();
            $table->foreignId('created_by')->nullable()->constrained('users')->nullOnDelete();
            $table->timestamps();

            $table->unique(['family_id', 'name']);
            $table->index(['family_id', 'archived_at']);
        });

        Schema::create('household_memberships', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->foreignId('household_id')->constrained('households')->cascadeOnDelete();
            $table->foreignId('family_membership_id')->constrained('family_members')->cascadeOnDelete();
            $table->timestamps();

            $table->unique(['family_id', 'family_membership_id']);
            $table->unique(['household_id', 'family_membership_id']);
        });
    }

    public function down(): void
    {
        Schema::dropIfExists('household_memberships');
        Schema::dropIfExists('households');
    }
};
