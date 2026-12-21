import { test, describe } from 'node:test';
import assert from 'node:assert/strict';
import { runCheck } from './check.mjs';

function mockFetch(responses) {
  return async (url) => {
    const matched = Object.entries(responses).find(([pattern]) => url.includes(pattern));
    if (!matched) {
      return {
        ok: false,
        status: 404,
        statusText: 'Not Found',
        json: async () => ({ error: 'Not Found' }),
      };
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

/**
 * A fetch stand-in for the storage pagination tests: /stats and
 * /health-score are fixed, but /storage is served page by page, keyed by
 * the cursor query parameter ("" for the first page).
 */
function paginatedFetch({ statsBody, healthBody, storagePages }) {
  return async (url) => {
    if (url.includes('/stats')) {
      return { ok: true, status: 200, statusText: 'OK', json: async () => statsBody };
    }
    if (url.includes('/health-score')) {
      return { ok: true, status: 200, statusText: 'OK', json: async () => healthBody };
    }
    if (url.includes('/storage')) {
      const match = url.match(/[?&]cursor=([^&]*)/);
      const cursor = match ? decodeURIComponent(match[1]) : '';
      const page = storagePages[cursor];
      if (!page) {
        return { ok: false, status: 404, statusText: 'Not Found', json: async () => ({}) };
      }
      return { ok: true, status: 200, statusText: 'OK', json: async () => page };
    }
    return { ok: false, status: 404, statusText: 'Not Found', json: async () => ({}) };
  };
}

describe('sorolens-check action', () => {
  const contractId = 'CAVRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5';

  test('passes when contract TTL and health score exceed thresholds', async () => {
    const fetchImpl = mockFetch({
      '/stats': {
        body: { last_synced_ledger: 1000, storage_count: 2 },
      },
      '/storage': {
        body: {
          storage: [
            { key_xdr: 'AAAA1111', durability: 'persistent', ledgers_until_expiry: 500 },
            { key_xdr: 'AAAA2222', durability: 'instance', ledgers_until_expiry: 800 },
          ],
          next_cursor: '',
        },
      },
      '/health-score': {
        body: { contract_id: contractId, score: 92 },
      },
    });

    const logs = [];
    const outputs = await runCheck({
      contractId,
      apiUrl: 'https://api.sorolens.xyz',
      minTtlLedgers: 400,
      minHealthScore: 85,
      fetchImpl,
      log: (msg) => logs.push(msg),
    });

    assert.equal(outputs.status, 'passed');
    assert.equal(outputs['health-score'], '92');
    assert.equal(outputs['min-ttl'], '500');
    assert.equal(outputs['storage-count'], '2');
  });

  test('fails when storage TTL is below min-ttl-ledgers threshold', async () => {
    const fetchImpl = mockFetch({
      '/stats': {
        body: { last_synced_ledger: 1000 },
      },
      '/storage': {
        body: {
          storage: [
            { key_xdr: 'AAAA1111', durability: 'persistent', ledgers_until_expiry: 150 },
          ],
          next_cursor: '',
        },
      },
      '/health-score': {
        body: { contract_id: contractId, score: 90 },
      },
    });

    const errors = [];
    await assert.rejects(
      async () => {
        await runCheck({
          contractId,
          minTtlLedgers: 200,
          fetchImpl,
          errorLog: (msg) => errors.push(msg),
        });
      },
      /violat/
    );

    assert.equal(errors.some((e) => e.includes('150 ledgers remaining')), true);
  });

  test('fails when health score is below min-health-score threshold', async () => {
    const fetchImpl = mockFetch({
      '/stats': {
        body: { last_synced_ledger: 1000 },
      },
      '/storage': {
        body: { storage: [], next_cursor: '' },
      },
      '/health-score': {
        body: { contract_id: contractId, score: 65 },
      },
    });

    const errors = [];
    await assert.rejects(
      async () => {
        await runCheck({
          contractId,
          minHealthScore: 80,
          fetchImpl,
          errorLog: (msg) => errors.push(msg),
        });
      },
      /Contract health score is 65, below threshold 80/
    );

    assert.equal(errors.some((e) => e.includes('Contract health score is 65')), true);
  });

  test('evaluates the TTL threshold and totals across every storage page', async () => {
    // 200 healthy keys on page one, one short-lived key on page two: the
    // most urgent key is not on the page the check used to stop at.
    const healthyPage = {
      storage: Array.from({ length: 200 }, (_, i) => ({
        key_xdr: `AAAA${String(i).padStart(4, '0')}`,
        durability: 'persistent',
        ledgers_until_expiry: 5000,
      })),
      next_cursor: 'page2',
    };
    const shortLivedPage = {
      storage: [{ key_xdr: 'SHORTLIVED', durability: 'persistent', ledgers_until_expiry: 50 }],
      next_cursor: '',
    };
    const fetchImpl = paginatedFetch({
      statsBody: { last_synced_ledger: 1000 },
      healthBody: { contract_id: contractId, score: 95 },
      storagePages: { '': healthyPage, page2: shortLivedPage },
    });

    const errors = [];
    await assert.rejects(
      async () => {
        await runCheck({
          contractId,
          minTtlLedgers: 100,
          fetchImpl,
          errorLog: (msg) => errors.push(msg),
        });
      },
      /violat/
    );

    assert.equal(errors.some((e) => e.includes('50 ledgers remaining')), true);
  });

  test('passing run reports the min TTL and the count across every page', async () => {
    const page1 = {
      storage: Array.from({ length: 200 }, (_, i) => ({
        key_xdr: `AAAA${String(i).padStart(4, '0')}`,
        durability: 'persistent',
        ledgers_until_expiry: 5000,
      })),
      next_cursor: 'page2',
    };
    const page2 = {
      storage: [{ key_xdr: 'LASTPAGE', durability: 'persistent', ledgers_until_expiry: 3000 }],
      next_cursor: '',
    };
    const fetchImpl = paginatedFetch({
      statsBody: { last_synced_ledger: 1000 },
      healthBody: { contract_id: contractId, score: 95 },
      storagePages: { '': page1, page2 },
    });

    const outputs = await runCheck({ contractId, minTtlLedgers: 100, fetchImpl });
    assert.equal(outputs.status, 'passed');
    assert.equal(outputs['storage-count'], '201');
    assert.equal(outputs['min-ttl'], '3000');
  });

  test('stops with a diagnostic rather than looping forever on a repeated cursor', async () => {
    const loopingPage = {
      storage: [{ key_xdr: 'LOOP0000', durability: 'persistent', ledgers_until_expiry: 5000 }],
      next_cursor: 'again',
    };
    const fetchImpl = paginatedFetch({
      statsBody: { last_synced_ledger: 1000 },
      healthBody: { contract_id: contractId, score: 95 },
      // "again" points right back at a page whose own next_cursor is
      // "again" again: a cursor that never advances.
      storagePages: { '': loopingPage, again: loopingPage },
    });

    const errors = [];
    await assert.rejects(
      async () => {
        await runCheck({ contractId, minTtlLedgers: 1, fetchImpl, errorLog: (msg) => errors.push(msg) });
      },
      /violat/
    );
    assert.equal(errors.some((e) => e.includes('cursor repeated')), true);
  });

  test('throws an error if contractId is missing', async () => {
    await assert.rejects(
      async () => {
        await runCheck({ contractId: '' });
      },
      /contract-id is required/
    );
  });

  test('rejects invalid threshold inputs before fetching stats', async () => {
    const fetchImpl = async () => {
      throw new Error('fetch should not be called');
    };

    await assert.rejects(
      async () => runCheck({ contractId, minTtlLedgers: 'abc', fetchImpl }),
      /min-ttl-ledgers/
    );
    await assert.rejects(
      async () => runCheck({ contractId, minTtlLedgers: -5, fetchImpl }),
      /min-ttl-ledgers/
    );
    await assert.rejects(
      async () => runCheck({ contractId, minHealthScore: 101, fetchImpl }),
      /min-health-score/
    );

    const okFetch = mockFetch({
      '/stats': { body: { last_synced_ledger: 1000 } },
      '/storage': { body: { storage: [], next_cursor: '' } },
      '/health-score': { body: { contract_id: contractId, score: 90 } },
    });
    const outputs = await runCheck({ contractId, minTtlLedgers: 0, minHealthScore: 0, fetchImpl: okFetch });
    assert.equal(outputs.status, 'passed');
  });
});
