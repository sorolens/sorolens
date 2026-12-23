import Link from "next/link";
import { StorageDiffView } from "@/components/compare/StorageDiffView";
import type { StorageDurability } from "@/hooks/useStorageDiff";

interface StorageDiffPageProps {
  params: Promise<{ id: string }>;
  searchParams: Promise<{
    from?: string;
    to?: string;
    prefix?: string;
    durability?: string;
  }>;
}

const DURABILITIES: StorageDurability[] = [
  "temporary",
  "persistent",
  "instance",
];

function parseLedger(raw: string | undefined): number | undefined {
  if (!raw) return undefined;
  const n = Number(raw);
  return Number.isInteger(n) && n > 0 ? n : undefined;
}

/**
 * Storage entry diff between two ledgers (issue #783). Server component: the
 * ?from=&to=&prefix=&durability= query makes every view a shareable deep
 * link; the interactive diff lives in the client StorageDiffView.
 */
export default async function StorageDiffPage({
  params,
  searchParams,
}: StorageDiffPageProps) {
  const { id } = await params;
  const query = await searchParams;
  const durability = DURABILITIES.find((d) => d === query.durability) ?? "";

  return (
    <div className="flex flex-col gap-4">
      <div className="flex flex-col gap-1">
        <Link
          href={`/contracts/${encodeURIComponent(id)}`}
          className="text-sm text-[var(--color-accent-text)] hover:underline"
        >
          Back to contract
        </Link>
        <h1 className="text-2xl font-semibold text-[var(--color-text-primary)]">
          Storage Diff
        </h1>
        <p className="break-all font-mono text-xs text-[var(--color-text-secondary)]">
          {id}
        </p>
      </div>
      <StorageDiffView
        contractId={id}
        initialFrom={parseLedger(query.from)}
        initialTo={parseLedger(query.to)}
        initialPrefix={query.prefix ?? ""}
        initialDurability={durability}
      />
    </div>
  );
}
