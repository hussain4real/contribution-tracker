import assert from 'node:assert/strict';
import test from 'node:test';
import { paymentSelection, selectedFirst } from '../resources/js/lib/paymentSelection.ts';

const dues = [{ id: 4 }, { id: 11 }];
const campaigns = [{ id: 4 }, { id: 17 }];
const page = '/f/first-family/pay';

test('Self-Pay opens a linked item on the correct tab with no other selection', () => {
    assert.deepEqual(paymentSelection(page + '?obligation=17#section', dues, campaigns), {
        mode: 'campaign', contributions: [], campaign: 17, unavailable: false,
    });
    assert.deepEqual(paymentSelection(page + '?contribution=4', dues, campaigns), {
        mode: 'contributions', contributions: [4], campaign: null, unavailable: false,
    });
    assert.deepEqual(paymentSelection(page + '?contribution=choose', dues, campaigns), {
        mode: 'contributions', contributions: [], campaign: null, unavailable: false,
    });
});

test('missing, malformed, stale and ambiguous targets never select a different payable item', () => {
    for (const query of [
        'contribution=17', 'obligation=11', 'obligation=999', 'contribution=',
        'obligation=-17', 'obligation=017', 'contribution=4.0', 'obligation=1e1',
        'obligation=17&contribution=4', 'contribution=11&contribution=11', 'obligation[]=17',
        'obligation=17&amount=1', 'contribution=choose&obligation=4', 'amount=500',
    ]) {
        const state = paymentSelection(page + '?' + query, dues, campaigns);
        assert.equal(state.unavailable, true, query);
        assert.deepEqual(state.contributions, [], query);
        assert.equal(state.campaign, null, query);
    }
    const stale = paymentSelection(page + '?contribution=choose', [], campaigns);
    assert.equal(stale.unavailable, true);
    assert.equal(stale.campaign, null);
});

test('ordinary Self-Pay visits still open the first payable item', () => {
    assert.deepEqual(paymentSelection(page, dues, campaigns), {
        mode: 'contributions', contributions: [4], campaign: 4, unavailable: false,
    });
    assert.equal(paymentSelection(page, [], campaigns).mode, 'campaign');
});

test('a deep link surfaces the selected row without mutating the original order', () => {
    assert.deepEqual(selectedFirst(campaigns, 17), [{ id: 17 }, { id: 4 }]);
    assert.deepEqual(campaigns, [{ id: 4 }, { id: 17 }]);
    assert.equal(selectedFirst(campaigns, null), campaigns);
});
