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
        Schema::create('family_branches', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->string('name', 120);
            $table->string('slug', 120);
            $table->string('code', 32)->nullable();
            $table->boolean('is_head_office')->default(false);
            $table->timestamp('archived_at')->nullable();
            $table->foreignId('archived_by')->nullable()->constrained('users')->nullOnDelete();
            $table->timestamps();

            $table->unique(['family_id', 'slug']);
            $table->index(['family_id', 'archived_at']);
        });

        Schema::create('branch_memberships', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->foreignId('branch_id')->constrained('family_branches')->cascadeOnDelete();
            $table->foreignId('family_membership_id')->constrained('family_members')->cascadeOnDelete();
            $table->boolean('is_primary')->default(false);
            $table->boolean('is_branch_officer')->default(false);
            $table->timestamps();

            $table->unique(['branch_id', 'family_membership_id']);
            $table->index(['family_id', 'family_membership_id']);
        });

        Schema::create('family_roles', function (Blueprint $table): void {
            $table->id();
            $table->foreignId('family_id')->constrained()->cascadeOnDelete();
            $table->string('name', 80);
            $table->string('slug', 80);
            $table->boolean('is_system')->default(false);
            $table->string('system_key', 32)->nullable();
            $table->boolean('all_branches')->default(true);
            $table->json('permissions');
            $table->timestamps();

            $table->unique(['family_id', 'slug']);
            $table->unique(['family_id', 'system_key']);
        });

        Schema::table('families', function (Blueprint $table): void {
            $table->boolean('branches_enabled')->default(false)->after('member_financial_visibility');
        });

        Schema::table('family_members', function (Blueprint $table): void {
            $table->foreignId('family_role_id')->nullable()->after('role')->constrained('family_roles')->nullOnDelete();
            $table->foreignId('primary_branch_id')->nullable()->after('family_category_id')->constrained('family_branches')->nullOnDelete();

            $table->index(['family_id', 'family_role_id']);
            $table->index(['family_id', 'primary_branch_id']);
        });
    }

    /**
     * Reverse the migrations.
     */
    public function down(): void
    {
        Schema::table('family_members', function (Blueprint $table): void {
            $table->dropConstrainedForeignId('primary_branch_id');
            $table->dropConstrainedForeignId('family_role_id');
        });

        Schema::table('families', function (Blueprint $table): void {
            $table->dropColumn('branches_enabled');
        });

        Schema::dropIfExists('family_roles');
        Schema::dropIfExists('branch_memberships');
        Schema::dropIfExists('family_branches');
    }
};
