import {
    getCountries,
    getCountryCallingCode,
    isSupportedCountry,
    parsePhoneNumberFromString,
    type CountryCode,
} from 'libphonenumber-js/max';

export const maxInvitationContacts = 20;
export type InvitationContact = { name: string; choices: InvitationDestination[] };
export type InvitationDestination = { method: 'whatsapp' | 'email'; value: string };
type ContactField = 'tel' | 'email' | 'name';
type Contact = Partial<Record<ContactField, string[]>>;

type ContactPicker = {
    select: (fields: ContactField[], options: { multiple: true }) => Promise<Contact[]>;
    getProperties?: () => Promise<string[]>;
};

export function isContactInvitePrompt(text: string): boolean {
    return /^(?:please |help me |i want to )?invite(?: (?:a |one |new |a new |multiple |several )?(?:family )?(?:members?|contacts?|someone))?(?: from (?:my )?(?:phone )?contacts)?[.!?]?$/i.test(
        text.trim().replace(/\s+/g, ' '),
    );
}

const emailPattern = /^[^\s,;<>@\p{Cc}\p{Cf}]+@[^\s,;<>@\p{Cc}\p{Cf}]+\.[^\s,;<>@\p{Cc}\p{Cf}]+$/u;

// Keep literal lists on this device. Free-form requests still go through the assistant's approval flow.
export function invitationListPrompt(text: string): InvitationDestination[] | null {
    const match = /^(?:please\s+)?invite\s+(.+)$/is.exec(text.trim());
    if (!match) return null;
    const parts = match[1].split(/[,;][ \t]*\r?\n?|\r?\n|\s+and\s+/i).map((part) => part.trim());
    if (parts.some((part) => !emailPattern.test(part) && !/^\+?[\d(). -]*\d$/.test(part))) return null;
    return parts.map((value) => ({ method: value.includes('@') ? 'email' : 'whatsapp', value }));
}

function cleanPhone(value: string): string {
    return value.replace(/[\s().-]/g, '').replace(/^00/, '+');
}

export function isLocalPhone(value: string) {
    const number = cleanPhone(value);
    return Boolean(number) && !number.startsWith('+');
}

export function phoneForInvitation(value: string, country: string): string {
    const raw = cleanPhone(value);
    if (raw.startsWith('+')) return /^\+[1-9]\d{6,14}$/.test(raw) ? raw : '';
    if (!/^\d{5,15}$/.test(raw) || !isSupportedCountry(country)) return '';
    const number = parsePhoneNumberFromString(raw, { defaultCountry: country as CountryCode, extract: false });
    return number?.isValid() && number.country === country ? number.number : '';
}

export function invitationCountries() {
    const regions = typeof Intl.DisplayNames === 'function' ? new Intl.DisplayNames(['en'], { type: 'region' }) : null;
    return getCountries()
        .map((code) => ({
            code,
            label: `${regions?.of(code) ?? code} (+${getCountryCallingCode(code)})`,
        }))
        .sort((a, b) => a.label.localeCompare(b.label));
}

export function reviewDestinations(rows: (InvitationDestination & { country: string })[]) {
    const seen = new Map<string, number>();
    const issues: Record<number, string> = {};
    const contacts = rows.map(({ method, value, country }, index) => {
        const email = method === 'email';
        const destination = email ? value.trim().toLowerCase() : phoneForInvitation(value, country);
        if (email && (destination.length > 255 || !emailPattern.test(destination))) {
            issues[index] = 'Enter one valid email address.';
        } else if (!destination) {
            issues[index] = 'Check the number and country, or enter the full number starting with +.';
        } else if (seen.has(destination)) {
            issues[index] = `Same destination as contact ${seen.get(destination)}. Edit or remove this contact.`;
        } else {
            seen.set(destination, index + 1);
        }
        return destination;
    });
    return { contacts, issues };
}

export function checkSelectionSize(size: number) {
    if (size > maxInvitationContacts) {
        throw new Error(`Choose up to ${maxInvitationContacts} contacts at a time. No contacts were added.`);
    }
}

export function invitationDestinations(contact: Contact): InvitationDestination[] {
    const results: InvitationDestination[] = [];
    const numbers = new Set((contact.tel ?? []).map(cleanPhone));
    for (const value of numbers) {
        if (/^\+?[0-9]{5,15}$/.test(value)) results.push({ method: 'whatsapp', value });
    }
    const emails = new Set((contact.email ?? []).map((value) => value.trim().toLowerCase()));
    for (const value of emails) {
        if (value.length <= 255 && emailPattern.test(value)) {
            results.push({ method: 'email', value });
        }
    }
    return results;
}

function contactLabel(names: string[] = []): string {
    const limit = 80;
    for (const value of names) {
        const name = value
            .replace(/\p{Bidi_Control}/gu, '')
            .replace(/[\p{Cc}\s]+/gu, ' ')
            .trim();
        if (!name) continue;
        const characters = Array.from(name.slice(0, (limit + 1) * 2));
        return characters.length > limit ? characters.slice(0, limit - 1).join('') + '…' : name;
    }
    return '';
}

function invitationContact(contact: Contact): InvitationContact {
    return { name: contactLabel(contact.name), choices: invitationDestinations(contact) };
}

export async function getContactPicker() {
    if (typeof window === 'undefined' || !window.isSecureContext || window.top !== window) return null;
    const picker = (navigator as Navigator & { contacts?: ContactPicker }).contacts;
    if (typeof picker?.select !== 'function') return null;

    try {
        const fields: ContactField[] = ['tel', 'email', 'name'];
        const available = (await picker.getProperties?.()) ?? fields;
        const allowed = fields.filter((field) => available.includes(field));
        if (!allowed.includes('tel') && !allowed.includes('email')) return null;
        return async (): Promise<InvitationContact[] | null> => {
            const selected = await picker.select(allowed, { multiple: true });
            if (!selected.length) return null;
            checkSelectionSize(selected.length);
            return selected.map(invitationContact);
        };
    } catch {
        return null;
    }
}

function cardText(value: string) {
    return value.replace(/\\([nN,;\\])/g, (_, escaped: string) => (escaped.toLowerCase() === 'n' ? ' ' : escaped));
}

// Read one person's display name and destinations at a time. The files stay on the device.
export async function readContactCards(files: File[]): Promise<InvitationContact[]> {
    checkSelectionSize(files.length);
    const cards: InvitationContact[] = [];
    for (const file of files) {
        if (file.size > 1024 * 1024) throw new Error('Choose contact files smaller than 1 MB each.');
        const lines = (await file.text())
            .trim()
            .replace(/\r\n?/g, '\n')
            .replace(/\n[ \t]/g, '')
            .split('\n');
        let person: Contact | null = null;
        let structuredName = '';
        const before = cards.length;
        const invalid = 'Choose a valid contact file (.vcf). No contacts were added.';
        for (const line of lines) {
            if (!line.trim()) continue;
            if (/^BEGIN:VCARD$/i.test(line)) {
                if (person) throw new Error(invalid);
                checkSelectionSize(cards.length + 1);
                person = { name: [], tel: [], email: [] };
                structuredName = '';
                continue;
            }
            if (!person) throw new Error(invalid);
            if (/^END:VCARD$/i.test(line)) {
                person.name?.push(structuredName);
                cards.push(invitationContact(person));
                person = null;
                continue;
            }
            if (/^(?:BEGIN|END):/i.test(line)) throw new Error(invalid);
            const match = /^(?:[\w-]+\.)?(tel|email|fn|n)(;[^:]*)?:(.*)$/i.exec(line);
            if (!match || /encoding=/i.test(match[2] ?? '')) continue;
            const key = match[1].toLowerCase();
            if (key === 'fn') {
                person.name?.push(cardText(match[3]));
            } else if (key === 'n') {
                const [family, given, middle] = match[3].split(/(?<!\\);/, 3);
                structuredName = [given, middle, family].filter(Boolean).map(cardText).join(' ');
            } else if (key === 'tel') {
                person.tel?.push(match[3].replace(/^tel:/i, ''));
            } else {
                person.email?.push(match[3].replace(/^mailto:/i, ''));
            }
        }
        if (person || before === cards.length) throw new Error(invalid);
    }
    return cards;
}
