<?php

declare(strict_types=1);

namespace App\Enums;

enum FamilyPermission: string
{
    case MembersView = 'members.view';
    case MembersManage = 'members.manage';
    case PaymentsRecord = 'payments.record';
    case PaymentsReverse = 'payments.reverse';
    case ExpensesRecord = 'expenses.record';
    case ExpensesApprove = 'expenses.approve';
    case ReportsView = 'reports.view';
    case ReportsCrossBranch = 'reports.cross_branch';
    case ExportsDownload = 'exports.download';
    case ReconciliationManage = 'reconciliation.manage';
    case CampaignsManage = 'campaigns.manage';
    case SchedulesManage = 'schedules.manage';
    case AuditsView = 'audits.view';
    case BranchesManage = 'branches.manage';
    case RolesManage = 'roles.manage';

    /**
     * @return list<string>
     */
    public static function allValues(): array
    {
        return array_map(
            static fn (self $permission): string => $permission->value,
            self::cases(),
        );
    }

    public function label(): string
    {
        return match ($this) {
            self::MembersView => 'View all members',
            self::MembersManage => 'Manage & archive members',
            self::PaymentsRecord => 'Record manual payments & adjustments',
            self::PaymentsReverse => 'Reverse posted entries',
            self::ExpensesRecord => 'Record expenses & submit requests',
            self::ExpensesApprove => 'Approve expense requests',
            self::ReportsView => 'View financial reports',
            self::ReportsCrossBranch => 'View cross-branch reports',
            self::ExportsDownload => 'Download CSV/PDF exports',
            self::ReconciliationManage => 'Manage bank reconciliation',
            self::CampaignsManage => 'Manage campaigns & obligations',
            self::SchedulesManage => 'Manage report & expense schedules',
            self::AuditsView => 'View family activity & audit log',
            self::BranchesManage => 'Manage organization branches',
            self::RolesManage => 'Manage custom roles & permissions',
        };
    }

    public function group(): string
    {
        return match ($this) {
            self::MembersView, self::MembersManage => 'Members',
            self::PaymentsRecord, self::PaymentsReverse, self::ExpensesRecord, self::ExpensesApprove => 'Transactions',
            self::ReportsView, self::ReportsCrossBranch, self::ExportsDownload, self::SchedulesManage => 'Reporting & Exports',
            self::ReconciliationManage, self::CampaignsManage, self::AuditsView => 'Operations',
            self::BranchesManage, self::RolesManage => 'Organization Administration',
        };
    }

    public function isOwnershipCore(): bool
    {
        return in_array($this, [self::BranchesManage, self::RolesManage, self::MembersManage], true);
    }
}
