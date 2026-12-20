/**
 * Tests for apps/web/components/ResourceTrendChart.tsx (issue #184).
 *
 * vitest + testing-library + jsdom. recharts is mocked: ResponsiveContainer
 * needs real layout to render, so we assert on the props passed to the chart
 * primitives instead.
 */

// Registers jest-dom matchers with vitest, including their types.
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ResourceTrendChart } from "./ResourceTrendChart";
import type { ResourceTrendPoint } from "@/lib/types";

vi.mock("recharts", () => ({
  ResponsiveContainer: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="container">{children}</div>
  ),
  LineChart: ({
    data,
    children,
  }: {
    data?: unknown[];
    children?: React.ReactNode;
  }) => (
    <div data-testid="line-chart" data-points={data?.length ?? 0}>
      {children}
    </div>
  ),
  Line: ({ dataKey, name }: { dataKey?: string; name?: string }) => (
    <div data-testid="line" data-key={dataKey} data-name={name} />
  ),
  XAxis: () => null,
  YAxis: () => null,
  CartesianGrid: () => null,
  Tooltip: () => null,
  Legend: () => null,
}));

const POINT: ResourceTrendPoint = {
  date: "2026-07-03",
  avg_cpu_insn: 2000,
  avg_mem_byte: 600,
  avg_fee: 150,
  count: 2,
};

describe("ResourceTrendChart", () => {
  afterEach(() => {
    cleanup();
  });

  it("renders the empty state when there is no data", () => {
    render(<ResourceTrendChart data={[]} />);

    expect(screen.getByText("No resource usage data yet")).toBeVisible();
    expect(screen.queryByTestId("line-chart")).not.toBeInTheDocument();
  });

  it("renders one line per metric with the trend data", () => {
    render(
      <ResourceTrendChart data={[POINT, { ...POINT, date: "2026-07-04" }]} />
    );

    const chart = screen.getByTestId("line-chart");
    expect(chart).toHaveAttribute("data-points", "2");
    expect(
      screen.queryByText("No resource usage data yet")
    ).not.toBeInTheDocument();

    const lines = screen.getAllByTestId("line");
    expect(lines.map((l) => l.getAttribute("data-key"))).toEqual([
      "avg_cpu_insn",
      "avg_mem_byte",
      "avg_fee",
    ]);
  });
});

it("downloads only the selected series and current window after switching windows", async () => {
  let downloaded: Blob | undefined;
  vi.stubGlobal(
    "URL",
    class extends URL {
      static createObjectURL(blob: Blob) {
        downloaded = blob;
        return "blob:csv";
      }
      static revokeObjectURL = vi.fn();
    }
  );
  const click = vi
    .spyOn(HTMLAnchorElement.prototype, "click")
    .mockImplementation(() => {});
  try {
    render(
      <ResourceTrendChart
        data={[POINT, { ...POINT, date: "2026-07-30", avg_cpu_insn: 0 }]}
      />
    );
    fireEvent.change(screen.getByRole("combobox"), { target: { value: "7" } });
    expect(screen.getByTestId("line-chart")).toHaveAttribute(
      "data-points",
      "7"
    );
    fireEvent.click(screen.getByLabelText("Avg memory (bytes)"));
    fireEvent.click(screen.getByLabelText("Avg fee (stroops)"));
    expect(screen.getAllByTestId("line")).toHaveLength(1);
    fireEvent.click(screen.getByRole("button", { name: "Export CSV" }));
    const read = (blob: Blob) =>
      new Promise<string>((resolve) => {
        const reader = new FileReader();
        reader.onload = () => resolve(String(reader.result));
        reader.readAsText(blob);
      });
    const csv = await read(downloaded!);
    expect(csv.split("\r\n")).toHaveLength(9);
    expect(csv).toContain(
      "timestamp_utc,invocations_count,sample_status,avg_cpu_instructions"
    );
    expect(csv).toContain("2026-07-24T00:00:00.000Z,,missing,");
    expect(csv).toContain("2026-07-30T00:00:00.000Z,2,observed,0");
    expect(csv).not.toContain("2026-07-03");
    fireEvent.change(screen.getByRole("combobox"), { target: { value: "30" } });
    fireEvent.click(screen.getByRole("button", { name: "Export CSV" }));
    expect(await read(downloaded!)).toContain(
      "2026-07-03T00:00:00.000Z,2,observed,2000"
    );
    fireEvent.click(screen.getByLabelText("Avg CPU (insn)"));
    expect(screen.getByRole("button", { name: "Export CSV" })).toBeDisabled();
  } finally {
    cleanup();
    click.mockRestore();
    vi.unstubAllGlobals();
  }
});
