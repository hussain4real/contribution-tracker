<?php

declare(strict_types=1);

use Illuminate\Database\Migrations\Migration;
use Illuminate\Database\Schema\Blueprint;
use Illuminate\Support\Facades\Schema;

return new class extends Migration
{
    /**
     * @var list<string>
     */
    private const FAMILY_SCOPED_TABLES = [
        'contributions',
        'payment_batches',
        'expenses',
        'fund_adjustments',
        'campaigns',
        'reconciliation_periods',
        'report_schedules',
        'report_artifacts',
    ];

    /**
     * Run the migrations.
     */
    public function up(): void
    {
        foreach (self::FAMILY_SCOPED_TABLES as $tableName) {
            Schema::table($tableName, function (Blueprint $table): void {
                $table->foreignId('branch_id')->nullable()->after('family_id')->constrained('family_branches')->nullOnDelete();
                $table->index(['family_id', 'branch_id']);
            });
        }

        Schema::table('report_deliveries', function (Blueprint $table): void {
            $table->foreignId('branch_id')->nullable()->after('report_artifact_id')->constrained('family_branches')->nullOnDelete();
            $table->index('branch_id');
        });
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        Schema::table('report_deliveries', function (Blueprint $table): void {
            $table->dropConstrainedForeignId('branch_id');
        });

        foreach (array_reverse(self::FAMILY_SCOPED_TABLES) as $tableName) {
            Schema::table($tableName, function (Blueprint $table): void {
                $table->dropConstrainedForeignId('branch_id');
            });
        }
    }
};
