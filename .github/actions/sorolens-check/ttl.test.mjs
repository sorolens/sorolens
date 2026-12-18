import { test, describe } from 'node:test';
import assert from 'node:assert/strict';
import { runCheck } from './check.mjs';

function mockFetch(responses) {
  return async (url) => {
    const matched = Object.entries(responses).find(([pattern]) => url.includes(pattern));
    if (!matched) {
      return { ok: false, status: 404, statusText: 'Not Found', json: async () => ({}) };
    }
    const [, res] = matched;
    return {
      ok: res.status ? res.status >= 200 && res.status < 300 : true,
      status: res.status ?? 200,
      statusText: res.statusText ?? 'OK',
      json: async () => res.body,
    };
  };
}

const contractId = 'CAVRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5';

describe('sorolens-check TTL availability', () => {
  test('missing synced ledger fails an absolute expiry check instead of using zero', async () => {
    const fetchImpl = mockFetch({
      '/stats': { body: {} },
      '/storage': { body: { storage: [{ key_xdr: 'AAAA1111', durability: 'persistent', live_until_ledger: 1500 }] } },
      '/health-score': { body: { score: 95 } },
    });
    const errors = [];
    await assert.rejects(
      async () => runCheck({ contractId, minTtlLedgers: 100, fetchImpl, errorLog: (m) => errors.push(m) }),
      /reference ledger/
    );
    assert.equal(errors.some((e) => e.includes('absolute expiry')), true);
  });

  test('an entry without expiry data fails a required TTL check', async () => {
    const fetchImpl = mockFetch({
      '/stats': { body: { last_synced_ledger: 1000 } },
      '/storage': { body: { storage: [{ key_xdr: 'AAAA1111', durability: 'persistent' }] } },
      '/health-score': { body: { score: 95 } },
    });
    await assert.rejects(
      async () => runCheck({ contractId, minTtlLedgers: 100, fetchImpl }),
      /no readable expiry data/
    );
  });

  test('honors an explicit current-ledger override over the synced ledger', async () => {
    const fetchImpl = mockFetch({
      '/stats': { body: { last_synced_ledger: 100 } },
      '/storage': { body: { storage: [{ key_xdr: 'AAAA1111', durability: 'persistent', live_until_ledger: 1500 }] } },
      '/health-score': { body: { score: 95 } },
    });
    const outputs = await runCheck({
      contractId, minTtlLedgers: 400, currentLedger: 1000, fetchImpl,
    });
    assert.equal(outputs.status, 'passed');
    assert.equal(outputs['min-ttl'], '500');
  });

  test('an empty storage list cannot satisfy a required TTL check', async () => {
    const fetchImpl = mockFetch({
      '/stats': { body: { last_synced_ledger: 1000 } },
      '/storage': { body: { storage: [] } },
      '/health-score': { body: { score: 95 } },
    });
    await assert.rejects(
      async () => runCheck({ contractId, minTtlLedgers: 100, fetchImpl }),
      /no storage entries/
    );
  });

  test('unknown min-ttl is empty and measured zero stays zero', async () => {
    const empty = mockFetch({
      '/stats': { body: { last_synced_ledger: 1000 } },
      '/storage': { body: { storage: [] } },
      '/health-score': { body: { score: 95 } },
    });
    const unknown = await runCheck({ contractId, fetchImpl: empty });
    assert.equal(unknown['min-ttl'], '');

    const zero = mockFetch({
      '/stats': { body: { last_synced_ledger: 1000 } },
      '/storage': { body: { storage: [{ key_xdr: 'AAAA1111', ledgers_until_expiry: 0 }] } },
      '/health-score': { body: { score: 95 } },
    });
    const measured = await runCheck({ contractId, fetchImpl: zero });
    assert.equal(measured['min-ttl'], '0');
  });
});
