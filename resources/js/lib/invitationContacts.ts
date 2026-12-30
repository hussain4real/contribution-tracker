export type InvitationDestination = { method: 'whatsapp' | 'email'; value: string };
type ContactField = 'tel' | 'email';
type Contact = Partial<Record<ContactField, string[]>>;

type ContactPicker = {
    select: (fields: ContactField[], options: { multiple: false }) => Promise<Contact[]>;
    getProperties?: () => Promise<string[]>;
};

export function isContactInvitePrompt(text: string): boolean {
    return /^(?:please |help me |i want to )?invite(?: (?:a |one |new |a new )?(?:family )?(?:members?|contacts?|someone))?(?: from (?:my )?(?:phone )?contacts)?[.!?]?$/i.test(
        text.trim().replace(/\s+/g, ' '),
    );
}

export function phoneForInvitation(value: string): string {
    return value.replace(/[\s().-]/g, '').replace(/^00/, '+');
}

export function invitationDestinations(contact: Contact): InvitationDestination[] {
    const results: InvitationDestination[] = [];
    const numbers = new Set((contact.tel ?? []).map(phoneForInvitation));
    for (const value of numbers) {
        if (/^\+?[0-9]{5,15}$/.test(value)) results.push({ method: 'whatsapp', value });
    }
    const emails = new Set((contact.email ?? []).map((value) => value.trim().toLowerCase()));
    for (const value of emails) {
        if (value.length <= 255 && /^[^\s,;<>@]+@[^\s,;<>@]+\.[^\s,;<>@]+$/.test(value)) {
            results.push({ method: 'email', value });
        }
    }
    return results;
}

export async function getContactPicker() {
    if (typeof window === 'undefined' || !window.isSecureContext || window.top !== window) return null;
    const picker = (navigator as Navigator & { contacts?: ContactPicker }).contacts;
    if (typeof picker?.select !== 'function') return null;

    try {
        const fields: ContactField[] = ['tel', 'email'];
        const available = (await picker.getProperties?.()) ?? fields;
        const allowed = fields.filter((field) => available.includes(field));
        if (!allowed.length) return null;
        return async (): Promise<InvitationDestination[] | null> => {
            const selected = await picker.select(allowed, { multiple: false });
            if (!selected.length) return null;
            return selected.length === 1 ? invitationDestinations(selected[0]) : [];
        };
    } catch {
        return null;
    }
}

// Parse only destinations from one vCard in memory. The file never leaves the device.
export async function readContactCard(file: File): Promise<InvitationDestination[]> {
    if (file.size > 1024 * 1024) throw new Error('Choose a contact card smaller than 1 MB or paste the details below.');
    const lines = (await file.text())
        .trim()
        .replace(/\r\n?/g, '\n')
        .replace(/\n[ \t]/g, '')
        .split('\n');
    if (
        lines[0]?.toUpperCase() !== 'BEGIN:VCARD' ||
        lines.at(-1)?.toUpperCase() !== 'END:VCARD' ||
        lines.slice(1, -1).some((line) => /^(?:BEGIN|END):/i.test(line))
    ) {
        throw new Error('Choose a .vcf file for just one person.');
    }
    const contact: Contact = { tel: [], email: [] };
    for (const line of lines) {
        const match = /^(?:[\w-]+\.)?(tel|email)(;[^:]*)?:(.*)$/i.exec(line);
        if (!match || /encoding=/i.test(match[2] ?? '')) continue;
        if (match[1].toLowerCase() === 'tel') {
            contact.tel?.push(match[3].replace(/^tel:/i, ''));
        } else {
            contact.email?.push(match[3].replace(/^mailto:/i, ''));
        }
    }
    return invitationDestinations(contact);
}
