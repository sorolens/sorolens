import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ContractForecastChart } from "./ContractForecastChart";

const getContractForecast = vi.fn();

vi.mock("@/lib/api", () => ({
  getContractForecast: (...args: unknown[]) => getContractForecast(...args),
}));

vi.mock("recharts", () => ({
  Area: () => null,
  AreaChart: ({
    children,
    data,
  }: {
    children: React.ReactNode;
    data: unknown[];
  }) => (
    <div data-testid="area-chart" data-points={data.length}>
      {children}
    </div>
  ),
  CartesianGrid: () => null,
  Line: () => null,
  ResponsiveContainer: ({ children }: { children: React.ReactNode }) => (
    <div>{children}</div>
  ),
  Tooltip: () => null,
  XAxis: () => null,
  YAxis: () => null,
}));

afterEach(() => {
  cleanup();
  getContractForecast.mockReset();
});

const forecast = {
  contract_id: "contract-1",
  lookback_days: 90,
  series: [
    {
      metric: "fees",
      horizon: 30,
      daily_count: 2,
      points: [
        { date: "2026-10-18", value: 100, lower: 80, upper: 120 },
        { date: "2026-10-19", value: 110, lower: 85, upper: 135 },
      ],
    },
    { metric: "invocations", horizon: 30, daily_count: 0, points: [] },
    { metric: "events", horizon: 30, daily_count: 0, points: [] },
  ],
};

describe("ContractForecastChart", () => {
  it("renders forecast range and fetches the selected horizon", async () => {
    getContractForecast.mockResolvedValue(forecast);
    render(<ContractForecastChart contractId="contract-1" />);

    expect(await screen.findByTestId("forecast-chart")).toHaveAttribute(
      "aria-label",
      "Fees forecast with 95% confidence range"
    );
    expect(screen.getByTestId("area-chart")).toHaveAttribute(
      "data-points",
      "2"
    );

    fireEvent.change(screen.getByLabelText("Forecast horizon"), {
      target: { value: "14" },
    });
    await waitFor(() =>
      expect(getContractForecast).toHaveBeenLastCalledWith("contract-1", 14)
    );
  });

  it("tabulates the plotted series for the selected metric and horizon", async () => {
    getContractForecast.mockImplementation(
      async (_id: string, horizon: number) => ({
        ...forecast,
        series: [
          {
            metric: "fees",
            horizon,
            daily_count: 1,
            points: [
              { date: `fees-${horizon}`, value: 100, lower: 0, upper: null },
            ],
          },
          {
            metric: "events",
            horizon,
            daily_count: 1,
            points: [{ date: `events-${horizon}`, value: 7, upper: 9 }],
          },
        ],
      })
    );
    render(<ContractForecastChart contractId="contract-1" />);
    const cells = async (date: string) =>
      Array.from(
        (await screen.findByRole("rowheader", { name: date, hidden: true }))
          .parentElement!.children,
        (cell) => cell.textContent
      );

    expect(await cells("fees-30")).toEqual([
      "fees-30",
      "100",
      "0",
      "Not available",
    ]);
    expect(screen.getByText(/fees forecast in stroops/i)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("tab", { name: "Events" }));
    expect(await cells("events-30")).toEqual([
      "events-30",
      "7",
      "Not available",
      "9",
    ]);

    fireEvent.change(screen.getByLabelText("Forecast horizon"), {
      target: { value: "7" },
    });
    expect(await cells("events-7")).toHaveLength(4);
    expect(
      screen.queryByRole("rowheader", { name: "events-30", hidden: true })
    ).not.toBeInTheDocument();
    expect(screen.getByText(/7-day horizon/)).toBeInTheDocument();
  });

  it("shows an insufficient-data state", async () => {
    getContractForecast.mockResolvedValue({
      ...forecast,
      series: forecast.series.map((series) => ({ ...series, points: [] })),
    });
    render(<ContractForecastChart contractId="contract-1" />);

    expect(
      await screen.findByText(/not enough indexed data to forecast fees/i)
    ).toBeInTheDocument();
  });
});
