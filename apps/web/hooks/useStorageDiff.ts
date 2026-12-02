import { useState, useEffect, useCallback } from "react";
import { API_URL } from "../lib/config";

export type StorageDurability = "temporary" | "persistent" | "instance";

/** Decoded ScVal as returned by the API: a plain value or a typed object. */
export type DecodedValue = unknown;

export interface StorageDiffEntry {
  key: string;
  key_xdr?: string;
  durability: StorageDurability;
  value?: string;
  value_decoded?: DecodedValue;
  live_until_ledger?: number;
}

export interface StorageDiffChange {
  key: string;
  key_xdr?: string;
  durability: StorageDurability;
  old_value?: string;
  old_value_decoded?: DecodedValue;
  new_value?: string;
  new_value_decoded?: DecodedValue;
  old_live_until?: number;
  new_live_until?: number;
}

export interface StorageDiffResult {
  contract_id: string;
  from_ledger: number;
  to_ledger: number;
  truncated?: boolean;
  created: StorageDiffEntry[];
  changed: StorageDiffChange[];
  removed: StorageDiffEntry[];
  expired: StorageDiffEntry[];
}

export interface UseStorageDiffOptions {
  contractId: string;
  from?: number;
  to?: number;
  prefix?: string;
  durability?: StorageDurability | "";
}

/**
 * Renders a decoded storage value for display, preferring a human-readable
 * form, then the decoded JSON, then the raw XDR.
 */
export function formatStorageValue(
  decoded: DecodedValue,
  raw?: string
): string {
  if (decoded !== undefined && decoded !== null) {
    if (typeof decoded === "string") return decoded;
    if (typeof decoded === "number" || typeof decoded === "boolean") {
      return String(decoded);
    }
    if (typeof decoded === "object" && "human" in decoded) {
      const human = (decoded as { human?: unknown }).human;
      if (typeof human === "string" && human !== "") return human;
    }
    return JSON.stringify(decoded);
  }
  return raw ?? "";
}

/** Returns an error message when the ledger pair cannot produce a diff. */
export function validateLedgerRange(from?: number, to?: number): string | null {
  if (from === undefined || to === undefined) return null;
  if (!Number.isInteger(from) || !Number.isInteger(to) || from < 1 || to < 1) {
    return "Ledgers must be positive integers.";
  }
  if (from > to) return "The from ledger must not be after the to ledger.";
  return null;
}

async function readError(res: Response): Promise<string> {
  try {
    const body = await res.json();
    const message = body?.error?.message;
    if (typeof message === "string" && message !== "") return message;
  } catch {
    // fall through to the status message
  }
  return `Failed to fetch storage diff (HTTP ${res.status})`;
}

export function useStorageDiff({
  contractId,
  from,
  to,
  prefix,
  durability,
}: UseStorageDiffOptions) {
  const [data, setData] = useState<StorageDiffResult | null>(null);
  const [loading, setLoading] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);

  const fetchDiff = useCallback(async () => {
    if (!contractId || from === undefined || to === undefined) {
      setData(null);
      return;
    }
    const invalid = validateLedgerRange(from, to);
    if (invalid) {
      setData(null);
      setError(invalid);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const query = new URLSearchParams();
      query.set("from", String(from));
      query.set("to", String(to));
      if (prefix) query.set("prefix", prefix);
      if (durability) query.set("durability", durability);

      const res = await fetch(
        `${API_URL}/api/v1/contracts/${encodeURIComponent(contractId)}/storage/diff?${query.toString()}`
      );
      if (!res.ok) {
        throw new Error(await readError(res));
      }
      setData((await res.json()) as StorageDiffResult);
    } catch (err: unknown) {
      setData(null);
      setError(
        err instanceof Error && err.message
          ? err.message
          : "An unexpected error occurred"
      );
    } finally {
      setLoading(false);
    }
  }, [contractId, from, to, prefix, durability]);

  useEffect(() => {
    fetchDiff();
  }, [fetchDiff]);

  return { data, loading, error, refetch: fetchDiff };
}
