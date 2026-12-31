import assert from 'node:assert/strict';
import test from 'node:test';
import { getContactPicker, invitationDestinations, isContactInvitePrompt, readContactCards, invitationListPrompt, phoneForInvitation, reviewDestinations } from '../resources/js/lib/invitationContacts.ts';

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

test('contact picker only opens on demand for multiple contacts and supported fields', async (t) => {
    let calls = 0;
    browser(t, {
        getProperties: async () => ['tel', 'name', 'icon', 'address'],
        async select(fields, options) {
            calls++;
            assert.deepEqual(fields, ['tel', 'name']);
            assert.deepEqual(options, { multiple: true });
            return [{ tel: ['+1 (555) 010-0555'], name: ['As Admin'] }];
        },
    });
    const pick = await getContactPicker();
    assert.equal(calls, 0);
    assert.deepEqual(await pick(), [{ name: 'As Admin', choices: [{ method: 'whatsapp', value: '+15550100555' }] }]);
    assert.equal(calls, 1);
});

test('unavailable, denied or cancelled contact access never selects a destination', async (t) => {
    const picker = { select: async () => [] };
    const frame = browser(t, picker);
    const pick = await getContactPicker();
    assert.equal(await pick(), null);
    picker.select = async () => [{ email: ['a@example.test'] }, { email: ['b@example.test'] }];
    assert.deepEqual(await pick(), [
        { name: '', choices: [{ method: 'email', value: 'a@example.test' }] },
        { name: '', choices: [{ method: 'email', value: 'b@example.test' }] },
    ]);
    picker.select = async () => Array(21).fill({ tel: ['08031234567'] });
    await assert.rejects(pick, /up to 20/);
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

test('names stay paired through multiple choices and the review payload contains only destinations', async (t) => {
    browser(t, {
        getProperties: async () => ['email', 'name', 'tel', 'address', 'icon'],
        async select(fields) {
            assert.deepEqual(fields, ['tel', 'email', 'name']);
            return [
                { name: [' ', ' Adé\u202e\n  Musa '], tel: ['08031234567', '+97455551234'], email: ['kept-local@example.test'] },
                { tel: ['+15550100002'] },
                { name: ['Adé Musa'], email: ['NEXT@example.test'] },
                { name: ['No phone'] },
            ];
        },
    });
    const [first, second, third, missing] = await (await getContactPicker())();
    assert.equal(first.name, 'Adé Musa');
    assert.equal(second.name, '');
    assert.equal(third.name, 'Adé Musa');
    assert.deepEqual(missing, { name: 'No phone', choices: [] });
    const rows = [first, second, third].map((c) => ({ ...c, ...c.choices[0], country: 'NG' }));
    assert.deepEqual(reviewDestinations(rows), {
        contacts: ['+2348031234567', '+15550100002', 'next@example.test'], issues: {},
    });
    assert.deepEqual(reviewDestinations([{ ...rows[0], ...first.choices[1] }, rows[2]]).contacts, ['+97455551234', 'next@example.test']);
});

test('a picker without name support still allows multiple phone numbers', async (t) => {
    browser(t, {
        getProperties: async () => ['tel'],
        async select(fields) {
            assert.deepEqual(fields, ['tel']);
            return [{ tel: ['08031234567'] }, { tel: ['08031234568'] }];
        },
    });
    const contacts = await (await getContactPicker())();
    assert.equal(contacts.length, 2);
    assert.equal(contacts[0].name, '');
    assert.equal(contacts[1].choices[0].value, '08031234568');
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
    assert.deepEqual(await readContactCards([card]), [{ name: 'Unexpected Role', choices: [
        { method: 'whatsapp', value: '+15550100555' },
        { method: 'whatsapp', value: '+15550100556' },
        { method: 'email', value: 'ada@example.test' },
    ] }]);
});

test('read multiple vCards and files, keeping the alternatives for each person separate', async () => {
    const person = 'BEGIN:VCARD\nTEL:08031234567\nEND:VCARD\n';
    const email = 'BEGIN:VCARD\nEMAIL:first@example.test\nTEL:+15550100556\nEND:VCARD\n';
    assert.deepEqual(await readContactCards([file(person + email), file('BEGIN:VCARD\nFN:No number\nEND:VCARD')]), [
        { name: '', choices: [{ method: 'whatsapp', value: '08031234567' }] },
        { name: '', choices: [{ method: 'whatsapp', value: '+15550100556' }, { method: 'email', value: 'first@example.test' }] },
        { name: 'No number', choices: [] },
    ]);
    await assert.rejects(readContactCards([file(person.repeat(21))]), /up to 20/);
    await assert.rejects(readContactCards([file('name,email\n')]), /valid contact file/);
    await assert.rejects(readContactCards([file(person + 'BEGIN:VCARD')]), /valid contact file/);
    await assert.rejects(readContactCards([file('X'.repeat(1024 * 1024 + 1))]), /1 MB/);
});

test('vCards use each formatted name or its own structured fallback and ignore unrelated fields', async () => {
    const entries = await readContactCards([file([
        'BEGIN:VCARD', 'N:Other;Unused;;;', 'item1.FN;CHARSET=UTF-8:Musa\\, Ad', ' é\\nJr.', 'TEL:08031234567', 'END:VCARD',
        'BEGIN:VCARD', 'N:Okafor;Nneka;A.;;', 'EMAIL:ADA@example.test', 'END:VCARD',
        'BEGIN:VCARD', 'ORG:Not a contact', 'NOTE:FN:Wrong', 'TEL:+97455551234', 'END:VCARD',
    ].join('\r\n'))]);
    assert.deepEqual(entries.map((entry) => [entry.name, entry.choices[0].value]), [
        ['Musa, Adé Jr.', '08031234567'], ['Nneka A. Okafor', 'ada@example.test'], ['', '+97455551234'],
    ]);
});

test('an oversized contact name is shortened without splitting emoji or changing the number', async () => {
    const [entry] = await readContactCards([file('BEGIN:VCARD\nFN:' + '🌺'.repeat(1024) + '\nTEL:08031234567\nEND:VCARD')]);
    assert.equal(entry.name, '🌺'.repeat(79) + '…');
    assert.deepEqual(entry.choices, [{ method: 'whatsapp', value: '08031234567' }]);
});

test('local numbers use the selected region while explicit international destinations always win', () => {
    for (const raw of ['0803 123 4567', '8031234567', '(0803) 123-4567', '2348031234567']) {
        assert.equal(phoneForInvitation(raw, 'NG'), '+2348031234567');
    }
    assert.equal(phoneForInvitation('55551234', 'QA'), '+97455551234');
    assert.equal(phoneForInvitation('55551234', 'NG'), '');
    assert.equal(phoneForInvitation('00974-5555 1234', 'NG'), '+97455551234');
    assert.equal(phoneForInvitation('+44 20 7946 0958', ''), '+442079460958');
    assert.equal(phoneForInvitation('08031234567', ''), '');
    for (const raw of ['12345', '+', '08031234567 ext 8', '08031234567/08041234567']) {
        assert.equal(phoneForInvitation(raw, 'NG'), '');
    }
});

test('review a mixed list with a country override, repeated numbers and malformed entries', () => {
    const list = invitationListPrompt('Invite 08031234567, Ada@example.test\n55551234, +2348031234567, 123, ada@example.test');
    const review = reviewDestinations(list.map((row, i) => ({ ...row, country: i === 2 ? 'QA' : 'NG' })));
    assert.deepEqual(review.contacts.slice(0, 3), ['+2348031234567', 'ada@example.test', '+97455551234']);
    assert.deepEqual(Object.keys(review.issues), ['3', '4', '5']);
    assert.match(review.issues[3], /contact 1/);
    assert.match(review.issues[5], /contact 2/);
    for (const text of ['invite ada@example.test as admin', 'How do I invite?', 'Invite a@example.test, someone else']) {
        assert.equal(invitationListPrompt(text), null);
    }
});
