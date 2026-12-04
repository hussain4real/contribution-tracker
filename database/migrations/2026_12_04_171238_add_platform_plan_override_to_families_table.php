<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\DB;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    public function up(): void
    {
        if (DB::connection()->getDriverName() === 'sqlite') {
            // Laravel rebuilds the table for separate foreign key constraints on SQLite.
            DB::statement('alter table "families" add column "platform_plan_override_id" integer references "platform_plans" ("id") on delete restrict');
        } else {
            Schema::table('families', function (Blueprint $table): void {
                $table->foreignId('platform_plan_override_id')->nullable()->constrained('platform_plans')->restrictOnDelete();
            });
        }

        Schema::table('families', function (Blueprint $table): void {
            $table->index('platform_plan_override_id');
        });
    }

    public function down(): void
    {
        Schema::table('families', function (Blueprint $table): void {
            if (DB::connection()->getDriverName() !== 'sqlite') {
                $table->dropForeign(['platform_plan_override_id']);
            }
            $table->dropIndex(['platform_plan_override_id']);
            $table->dropColumn('platform_plan_override_id');
        });
    }
};
