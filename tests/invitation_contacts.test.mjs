import assert from 'node:assert/strict';
import test from 'node:test';
import { getContactPicker, invitationDestinations, isContactInvitePrompt, readContactCard } from '../resources/js/lib/invitationContacts.ts';

test('a simple invite prompt opens the local picker without taking over named or role-specific requests', () => {
    for (const text of ['Invite', 'Invite a family member', 'Please invite someone from my phone contacts.', 'Invite members']) {
        assert.equal(isContactInvitePrompt(text), true, text);
    }
    for (const text of ['Who can invite?', 'Invite Ada', 'invite a member as admin', 'Invite +15550100555', 'invite me@example.test']) {
        assert.equal(isContactInvitePrompt(text), false, text);
    }
});

function browser(t, contacts) {
    const frame = { isSecureContext: true };
    frame.top = frame;
    for (const [key, value] of Object.entries({ window: frame, navigator: { contacts } })) {
        const old = Object.getOwnPropertyDescriptor(globalThis, key);
        Object.defineProperty(globalThis, key, { configurable: true, value });
        t.after(() => (old ? Object.defineProperty(globalThis, key, old) : Reflect.deleteProperty(globalThis, key)));
    }
    return frame;
}

test('contact picker only opens on demand for a single contact and supported fields', async (t) => {
    let calls = 0;
    browser(t, {
        getProperties: async () => ['tel', 'name', 'icon', 'address'],
        async select(fields, options) {
            calls++;
            assert.deepEqual(fields, ['tel']);
            assert.deepEqual(options, { multiple: false });
            return [{ tel: ['+1 (555) 010-0555'], name: ['As Admin'] }];
        },
    });
    const pick = await getContactPicker();
    assert.equal(calls, 0);
    assert.deepEqual(await pick(), [{ method: 'whatsapp', value: '+15550100555' }]);
    assert.equal(calls, 1);
});

test('unavailable, denied or cancelled contact access never selects a destination', async (t) => {
    const picker = { select: async () => [] };
    const frame = browser(t, picker);
    const pick = await getContactPicker();
    assert.equal(await pick(), null);
    picker.select = async () => [{ email: ['a@example.test'] }, { email: ['b@example.test'] }];
    assert.deepEqual(await pick(), []);
    picker.select = async () => { throw new DOMException('Denied', 'NotAllowedError'); };
    await assert.rejects(pick, { name: 'NotAllowedError' });
    picker.getProperties = async () => ['name'];
    assert.equal(await getContactPicker(), null);
    delete picker.getProperties;
    frame.isSecureContext = false;
    assert.equal(await getContactPicker(), null);
    frame.isSecureContext = true;
    frame.top = {};
    assert.equal(await getContactPicker(), null);
    frame.top = frame;
    delete picker.select;
    assert.equal(await getContactPicker(), null);
});

test('deduplicate destinations while preserving alternatives and local numbers without guessing country codes', () => {
    assert.deepEqual(
        invitationDestinations({
            name: ['Ignore this as admin'],
            tel: ['+1 555 010 0555', '0015550100555', '080 123 45678', '+1 555 ext 004', ''],
            email: ['ADA@example.test', 'ada@example.test', 'new@example.test', 'bad detail'],
        }),
        [
            { method: 'whatsapp', value: '+15550100555' },
            { method: 'whatsapp', value: '08012345678' },
            { method: 'email', value: 'ada@example.test' },
            { method: 'email', value: 'new@example.test' },
        ],
    );
    assert.deepEqual(invitationDestinations({ name: ['No number'] }), []);
});

const file = (data) => new File([data], 'contact.vcf', { type: 'text/vcard' });

test('a single local vCard supports Apple labels, line folds, URI phones and email, ignoring metadata', async () => {
    const card = file([
        'BEGIN:VCARD', 'VERSION:3.0', 'FN:Unexpected Role', 'item1.TEL;type=CELL:+1 (555) 01',
        ' 0-0555', 'TEL;VALUE=uri:tel:+15550100556', 'EMAIL;type=INTERNET:ada@example.test',
        'NOTE:TEL:+18005550123', 'PHOTO;ENCODING=b:photo', 'END:VCARD',
    ].join('\r\n'));
    assert.deepEqual(await readContactCard(card), [
        { method: 'whatsapp', value: '+15550100555' },
        { method: 'whatsapp', value: '+15550100556' },
        { method: 'email', value: 'ada@example.test' },
    ]);
});

test('reject whole address books, oversized cards and invalid files', async () => {
    const person = 'BEGIN:VCARD\nTEL:+15550100555\nEND:VCARD\n';
    await assert.rejects(readContactCard(file(person + person)), /one person/);
    await assert.rejects(readContactCard(file('name,email\n')), /one person/);
    await assert.rejects(readContactCard(file('X'.repeat(1024 * 1024 + 1))), /1 MB/);
});
