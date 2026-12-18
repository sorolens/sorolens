import type { VolumePoint } from "./types";

function bucket(date: string): { at: number; step: number } | null {
  const daily = /^\d{4}-\d{2}-\d{2}$/.test(date);
  const hourly = /^\d{4}-\d{2}-\d{2}[ T]\d{2}:00(?::00(?:\.000)?)?Z?$/.test(
    date
  );
  if (!daily && !hourly) return null;
  const key = date.replace(" ", "T");
  const iso = daily
    ? `${key}T00:00:00.000Z`
    : key.length === 16
      ? `${key}:00.000Z`
      : key.endsWith("Z")
        ? key
        : `${key}Z`;
  const at = Date.parse(iso);
  return Number.isFinite(at)
    ? { at, step: daily ? 86_400_000 : 3_600_000 }
    : null;
}

/** Compare consecutive UTC buckets, never the samples on either side of a gap. */
export function compareEventVolume(data: VolumePoint[]) {
  const sorted = data
    .map((point) => ({ point, bucket: bucket(point.date) }))
    .sort((a, b) => (a.bucket?.at ?? Infinity) - (b.bucket?.at ?? Infinity));
  return sorted.map(({ point, bucket: current }, index) => {
    const previous = sorted[index - 1];
    const adjacent =
      current &&
      previous?.bucket &&
      current.step === previous.bucket.step &&
      current.at - previous.bucket.at === current.step &&
      Number.isFinite(point.count) &&
      Number.isFinite(previous.point.count);
    const previousCount = adjacent ? previous.point.count : null;
    return {
      ...point,
      previousCount,
      difference: previousCount === null ? null : point.count - previousCount,
    };
  });
}
