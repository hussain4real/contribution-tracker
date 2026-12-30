type Item = { id: number };
type Selection = {
    mode: 'contributions' | 'campaign';
    contributions: number[];
    campaign: number | null;
    unavailable: boolean;
};

// The link is a selection hint. Only the signed-in page's payable items supply IDs and amounts.
export function paymentSelection(url: string, dues: Item[], campaigns: Item[]): Selection {
    const path = url.split('#')[0];
    const start = path.indexOf('?');
    const params = new URLSearchParams(start < 0 ? '' : path.slice(start + 1));
    const mode = dues.length || !campaigns.length ? 'contributions' : 'campaign';
    if (!params.size) {
        return {
            mode,
            contributions: dues.length ? [dues[0].id] : [],
            campaign: campaigns[0]?.id ?? null,
            unavailable: false,
        };
    }

    const empty: Selection = { mode, contributions: [], campaign: null, unavailable: true };
    if (params.size !== 1) return empty;
    const due = params.get('contribution');
    if (due === 'choose' && dues.length) return { ...empty, mode: 'contributions', unavailable: false };
    const contribution = dues.find(({ id }) => String(id) === due);
    if (contribution) {
        return { ...empty, mode: 'contributions', contributions: [contribution.id], unavailable: false };
    }
    const obligation = params.get('obligation');
    const campaign = campaigns.find(({ id }) => String(id) === obligation);
    if (campaign) return { ...empty, mode: 'campaign', campaign: campaign.id, unavailable: false };
    return empty;
}

// Keep a linked installment in view on phones without moving rows as the member changes their selection.
export function selectedFirst<T extends Item>(items: T[], id?: number | null): T[] {
    const index = items.findIndex((item) => item.id === id);
    if (index <= 0) return items;
    return [items[index], ...items.slice(0, index), ...items.slice(index + 1)];
}
