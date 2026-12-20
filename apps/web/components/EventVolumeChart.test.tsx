/**
 * Tests for apps/web/components/EventVolumeChart.tsx (issue #627).
 *
 * vitest + testing-library + jsdom. recharts is mocked: ResponsiveContainer
 * needs real layout to render, so we assert on the props passed to the chart
 * primitives instead (same convention as ResourceTrendChart.test.tsx).
 */

// Registers jest-dom matchers with vitest, including their types.
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { EventVolumeChart } from "./EventVolumeChart";
import type { VolumePoint } from "@/lib/types";

const captured = vi.hoisted(() => ({
  data: [] as unknown[],
  tooltip: vi.fn(),
}));

vi.mock("recharts", () => ({
  AreaChart: ({
    data,
    children,
  }: {
    data?: unknown[];
    children?: React.ReactNode;
  }) => {
    captured.data = data ?? [];
    return (
      // Render inside <svg> so the gradient markup the component passes as
      // children does not trip React's unknown-tag warnings in jsdom.
      <div data-testid="area-chart" data-points={data?.length ?? 0}>
        <svg>{children}</svg>
      </div>
    );
  },
  Area: ({ dataKey, fill }: { dataKey?: string; fill?: string }) => (
    <div data-testid="area" data-key={dataKey} data-fill={fill} />
  ),
  ResponsiveContainer: ({ children }: { children?: React.ReactNode }) => (
    <div data-testid="container">{children}</div>
  ),
  XAxis: () => null,
  YAxis: () => null,
  CartesianGrid: () => null,
  Tooltip: (props: { content: unknown }) => {
    captured.tooltip(props.content);
    return null;
  },
}));

const POINT: VolumePoint = { date: "2026-07-03", ledger: 120_400, count: 6 };

describe("EventVolumeChart", () => {
  afterEach(() => {
    cleanup();
  });

  it("renders the empty state when there is no data", () => {
    render(<EventVolumeChart data={[]} />);

    expect(screen.getByText("No event volume data")).toBeVisible();
    expect(screen.queryByTestId("area-chart")).not.toBeInTheDocument();
  });

  it("renders an area series over the volume points", () => {
    render(
      <EventVolumeChart data={[POINT, { ...POINT, date: "2026-07-04" }]} />
    );

    expect(screen.getByTestId("area-chart")).toHaveAttribute(
      "data-points",
      "2"
    );
    expect(screen.queryByText("No event volume data")).not.toBeInTheDocument();

    const area = screen.getByTestId("area");
    expect(area).toHaveAttribute("data-key", "count");
    expect(area).toHaveAttribute("data-fill", "url(#eventVolumeGradient)");
  });
});

it("shows previous count and signed changes, with no comparison across a gap", () => {
  render(
    <EventVolumeChart
      data={[
        { ...POINT, date: "2026-07-01", count: 0 },
        { ...POINT, date: "2026-07-02", count: 5 },
        { ...POINT, date: "2026-07-03", count: 2 },
        { ...POINT, date: "2026-07-05", count: 8 },
      ]}
    />
  );
  const content = captured.tooltip.mock.lastCall?.[0] as (props: {
    active: boolean;
    payload: { payload: unknown }[];
  }) => React.ReactNode;
  cleanup();
  const view = render(
    <>{content({ active: true, payload: [{ payload: captured.data[1] }] })}</>
  );
  expect(
    screen.getByText("Previous interval").nextElementSibling
  ).toHaveTextContent("0");
  expect(screen.getByText("Change").nextElementSibling).toHaveTextContent("+5");
  view.rerender(
    <>{content({ active: true, payload: [{ payload: captured.data[2] }] })}</>
  );
  expect(screen.getByText("Change").nextElementSibling).toHaveTextContent("-3");
  view.rerender(
    <>{content({ active: true, payload: [{ payload: captured.data[3] }] })}</>
  );
  expect(screen.getAllByText("Not available")).toHaveLength(2);
  view.rerender(<>{content({ active: false, payload: [] })}</>);
  expect(view.container).toBeEmptyDOMElement();
  cleanup();
});
