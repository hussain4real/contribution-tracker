<?php

declare(strict_types=1);

namespace App\Enums;

enum CampaignAssignmentScope: string
{
    case AllMembers = 'all_members';
    case SelectedCategories = 'selected_categories';
    case SelectedMembers = 'selected_members';
    case Households = 'households';

    public function label(): string
    {
        return match ($this) {
            self::AllMembers => 'All active members',
            self::SelectedCategories => 'Selected categories',
            self::SelectedMembers => 'Selected members',
            self::Households => 'Households',
        };
    }
}
