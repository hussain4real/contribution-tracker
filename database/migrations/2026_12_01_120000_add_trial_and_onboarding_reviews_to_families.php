<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        Schema::table('families', function (Blueprint $table): void {
            $table->timestamp('trial_started_at')->nullable();
            $table->timestamp('details_reviewed_at')->nullable();
            $table->timestamp('contribution_rules_reviewed_at')->nullable();
        });
    }

    public function down(): void
    {
        Schema::table('families', function (Blueprint $table): void {
            $table->dropColumn(['trial_started_at', 'details_reviewed_at', 'contribution_rules_reviewed_at']);
        });
    }
};
