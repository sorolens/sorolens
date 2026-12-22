#!/usr/bin/env node

import fs from 'node:fs';

export async function runCheck(options = {}) {
  const contractId = options.contractId ?? process.env.INPUT_CONTRACT_ID ?? process.env.CONTRACT_ID;
  const apiUrl = (options.apiUrl ?? process.env.INPUT_API_URL ?? process.env.API_URL ?? 'https://api.sorolens.xyz').replace(/\/+$/, '');
  const apiKey = options.apiKey ?? process.env.INPUT_API_KEY ?? process.env.API_KEY ?? '';
  const rawMinTtlLedgers = options.minTtlLedgers ?? process.env.INPUT_MIN_TTL_LEDGERS ?? process.env.MIN_TTL_LEDGERS ?? 0;
  const rawMinHealthScore = options.minHealthScore ?? process.env.INPUT_MIN_HEALTH_SCORE ?? process.env.MIN_HEALTH_SCORE ?? 0;
  const overrideRaw = options.currentLedger ?? process.env.INPUT_CURRENT_LEDGER ?? process.env.CURRENT_LEDGER;
  const hasOverride = overrideRaw !== undefined && overrideRaw !== null && String(overrideRaw).trim() !== '';
  const parseLedger = (value) => {
    if (value === undefined || value === null || String(value).trim() === '') return null;
    const n = Number(value);
    return Number.isFinite(n) && n > 0 ? n : null;
  };
  let currentLedger = hasOverride ? parseLedger(overrideRaw) : null;

  const fetchImpl = options.fetchImpl ?? globalThis.fetch;
  const log = options.log ?? console.log;
  const errorLog = options.errorLog ?? console.error;

  const parseMinTtlLedgers = (value) => {
    const n = Number(value);
    if (!Number.isFinite(n) || !Number.isInteger(n) || n < 0) {
      throw new Error('min-ttl-ledgers must be a nonnegative integer (finite non-negative integer; minTtlLedgers/MIN_TTL_LEDGERS)');
    }
    return n;
  };
  const parseMinHealthScore = (value) => {
    const n = Number(value);
    if (!Number.isFinite(n) || !Number.isInteger(n) || n < 0) {
      throw new Error('min-health-score must be a nonnegative integer between 0 and 100 (must not exceed 100; at most 100; minHealthScore/MIN_HEALTH_SCORE)');
    }
    if (n > 100) {
      throw new Error('min-health-score must be a nonnegative integer between 0 and 100 (must not exceed 100; at most 100; minHealthScore/MIN_HEALTH_SCORE)');
    }
    return n;
  };

  const minTtlLedgers = parseMinTtlLedgers(rawMinTtlLedgers);
  const minHealthScore = parseMinHealthScore(rawMinHealthScore);

  if (!contractId) {
    throw new Error('contract-id is required');
  }

  const headers = {
    'Accept': 'application/json',
    'User-Agent': 'sorolens-check-action/1.0.0',
  };
  if (apiKey) {
    headers['X-API-Key'] = apiKey;
    headers['Authorization'] = `Bearer ${apiKey}`;
  }

  log(`[sorolens-check] Checking contract: ${contractId}`);
  log(`[sorolens-check] API URL: ${apiUrl}`);

  // 1. Fetch contract stats
  const statsRes = await fetchImpl(`${apiUrl}/api/v1/contracts/${contractId}/stats`, { headers });
  if (!statsRes.ok) {
    throw new Error(`Failed to fetch contract stats: ${statsRes.status} ${statsRes.statusText}`);
  }
  const stats = await statsRes.json();
  // An explicit override always wins. Otherwise use the API's synced ledger,
  // but keep a missing or unusable value as unknown rather than falling back
  // to ledger zero, which would make absolute expiries look healthy.
  if (!hasOverride) {
    currentLedger = parseLedger(stats.last_synced_ledger);
  }
  log(`[sorolens-check] Current reference ledger: ${currentLedger ?? 'unknown'}`);

  const failures = [];
  let minTtlFound = null;
  let storageCount = 0;
  let healthScore = null;

  // 2. Check storage TTL across every page, not just the first. The most
  // urgent key is wherever it sorts, which can be past page one, so the
  // threshold and the totals have to account for every page before either
  // is trusted (issue #953).
  let storageCursor = '';
  const seenStorageCursors = new Set();
  // A hard ceiling independent of the repeated-cursor check below, so a
  // server that always returns a new cursor (a bug, not a loop) cannot hang
  // the action forever.
  const maxStoragePages = 10000;
  let storagePages = 0;
  let storageFetchFailed = false;

  for (;;) {
    storagePages += 1;
    if (storagePages > maxStoragePages) {
      failures.push(`Storage pagination did not terminate after ${maxStoragePages} pages`);
      break;
    }

    const pageUrl = `${apiUrl}/api/v1/contracts/${contractId}/storage?limit=200${
      storageCursor ? `&cursor=${encodeURIComponent(storageCursor)}` : ''
    }`;
    const storageRes = await fetchImpl(pageUrl, { headers });
    if (!storageRes.ok) {
      if (minTtlLedgers > 0) {
        failures.push(`Failed to fetch contract storage: ${storageRes.status} ${storageRes.statusText}`);
      }
      storageFetchFailed = true;
      break;
    }

    const storageData = await storageRes.json();
    const entries = storageData.storage ?? [];
    storageCount += entries.length;
    log(`[sorolens-check] Retrieved ${entries.length} storage entries (page ${storagePages}, ${storageCount} total)`);

    for (const entry of entries) {
      const label = `${entry.durability ?? 'unknown'}, key: ${entry.key_xdr?.slice(0, 16)}...`;
      let ledgersRemaining = null;

      if (entry.ledgers_until_expiry != null) {
        const relative = Number(entry.ledgers_until_expiry);
        if (Number.isFinite(relative)) {
          ledgersRemaining = relative;
        }
      } else if (entry.live_until_ledger != null) {
        const expiry = Number(entry.live_until_ledger);
        if (currentLedger !== null && Number.isFinite(expiry)) {
          ledgersRemaining = expiry - currentLedger;
        } else if (minTtlLedgers > 0) {
          failures.push(`Storage entry (${label}) has an absolute expiry but no usable reference ledger`);
          continue;
        }
      }

      if (ledgersRemaining === null) {
        if (minTtlLedgers > 0) {
          failures.push(`Storage entry (${label}) has no readable expiry data; remaining TTL is unknown`);
        }
        continue;
      }

      if (minTtlFound === null || ledgersRemaining < minTtlFound) {
        minTtlFound = ledgersRemaining;
      }
      if (minTtlLedgers > 0 && ledgersRemaining < minTtlLedgers) {
        failures.push(`Storage entry (${label}) has ${ledgersRemaining} ledgers remaining, below threshold ${minTtlLedgers}`);
      }
    }

    const nextCursor = storageData.next_cursor ?? '';
    if (!nextCursor) break;
    if (seenStorageCursors.has(nextCursor)) {
      failures.push(`Storage pagination cursor repeated (${nextCursor}); stopping rather than looping forever`);
      break;
    }
    seenStorageCursors.add(nextCursor);
    storageCursor = nextCursor;
  }

  if (!storageFetchFailed && minTtlLedgers > 0 && storageCount === 0) {
    failures.push('Unable to measure remaining TTL: contract returned no storage entries');
  }

  // 3. Check health score if minHealthScore > 0 or for metrics
  const healthRes = await fetchImpl(`${apiUrl}/api/v1/contracts/${contractId}/health-score`, { headers });
  if (healthRes.ok) {
    const healthData = await healthRes.json();
    healthScore = healthData.score ?? healthData.health_score ?? null;
    log(`[sorolens-check] Contract composite health score: ${healthScore}`);
    if (minHealthScore > 0 && (healthScore == null || healthScore < minHealthScore)) {
      failures.push(`Contract health score is ${healthScore ?? 'unknown'}, below threshold ${minHealthScore}`);
    }
  } else if (minHealthScore > 0) {
    failures.push(`Failed to fetch contract health score: ${healthRes.status} ${healthRes.statusText}`);
  }

  const passed = failures.length === 0;

  // Output formatting
  const outputs = {
    status: passed ? 'passed' : 'failed',
    'health-score': healthScore != null ? String(healthScore) : '',
    'min-ttl': minTtlFound !== null ? String(minTtlFound) : '',
    'storage-count': String(storageCount),
  };

  if (process.env.GITHUB_OUTPUT) {
    const outputLines = Object.entries(outputs)
      .map(([k, v]) => `${k}=${v}\n`)
      .join('');
    try {
      fs.appendFileSync(process.env.GITHUB_OUTPUT, outputLines);
    } catch {
      // ignore
    }
  }

  if (process.env.GITHUB_STEP_SUMMARY) {
    const summary = [
      `### Sorolens Contract Check: \`${contractId}\``,
      '',
      `| Metric | Value | Threshold | Result |`,
      `| --- | --- | --- | --- |`,
      `| Status | **${passed ? 'PASSED ✅' : 'FAILED ❌'}** | - | ${passed ? '✅' : '❌'} |`,
      `| Storage Entries | ${storageCount} | - | ℹ️ |`,
      `| Min Remaining TTL | ${minTtlFound !== null ? `${minTtlFound} ledgers` : 'Unknown'} | ${minTtlLedgers > 0 ? minTtlLedgers + ' ledgers' : 'None'} | ${minTtlLedgers > 0 ? (minTtlFound !== null && minTtlFound >= minTtlLedgers ? '✅' : '❌') : 'ℹ️'} |`,
      `| Health Score | ${healthScore != null ? healthScore : 'N/A'} | ${minHealthScore > 0 ? minHealthScore : 'None'} | ${minHealthScore > 0 ? (healthScore != null && healthScore >= minHealthScore ? '✅' : '❌') : 'ℹ️'} |`,
      '',
      ...(failures.length > 0 ? ['#### Failures:', ...failures.map((f) => `- ❌ ${f}`)] : ['All assertions passed.']),
      '',
    ].join('\n');
    try {
      fs.appendFileSync(process.env.GITHUB_STEP_SUMMARY, summary);
    } catch {
      // ignore
    }
  }

  if (!passed) {
    for (const f of failures) {
      errorLog(`::error::${f}`);
    }
    const err = new Error(`sorolens-check failed with ${failures.length} threshold violation(s):\n${failures.join('\n')}`);
    err.failures = failures;
    throw err;
  }

  log(`[sorolens-check] ✅ All checks passed for contract ${contractId}`);
  return outputs;
}

const isEntry = process.argv[1] && import.meta.url.endsWith(process.argv[1].replace(/\\/g, '/'));
if (isEntry) {
  runCheck()
    .then(() => process.exit(0))
    .catch((err) => {
      console.error(`[sorolens-check] ❌ ${err.message}`);
      process.exit(1);
    });
}
