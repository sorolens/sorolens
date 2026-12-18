/**
 * DashboardGrid undo (#973): one previous validated layout is kept, the last
 * edit can be undone, and the restored layout is what a reload shows.
 */
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DASHBOARD_STORAGE_KEY } from "@/lib/dashboardLayout";
import { DashboardGrid } from "./DashboardGrid";

// The real widgets fetch live data; the layout is all these tests care about.
vi.mock("./widgets", () => ({
  StatsWidget: () => <p>stats body</p>,
  VolumeWidget: () => <p>volume body</p>,
  AlertsWidget: () => <p>alerts body</p>,
  HotContractsWidget: () => <p>hot contracts body</p>,
}));

const DEFAULT_ORDER = ["stats", "volume", "alerts", "hot_contracts"];

const order = () =>
  screen
    .queryAllByTestId(/^widget-/)
    .map((el) => el.getAttribute("data-testid")!.replace("widget-", ""));

const stored = () =>
  (
    JSON.parse(window.localStorage.getItem(DASHBOARD_STORAGE_KEY) ?? "null") as
      { id: string }[] | null
  )?.map((widget) => widget.id);

const undoButton = () =>
  screen.getByRole("button", { name: "Undo last change" });

describe("DashboardGrid undo (#973)", () => {
  beforeEach(() => window.localStorage.clear());
  afterEach(cleanup);

  it("undoes a removal, then a reorder, and persists each restored layout", () => {
    render(<DashboardGrid />);
    expect(order()).toEqual(DEFAULT_ORDER);
    expect(undoButton()).toBeDisabled();

    fireEvent.click(
      screen.getByRole("button", { name: "Remove Event volume" })
    );
    expect(order()).toEqual(["stats", "alerts", "hot_contracts"]);

    fireEvent.click(undoButton());
    expect(order()).toEqual(DEFAULT_ORDER);
    expect(stored()).toEqual(DEFAULT_ORDER);
    // Only the last edit is kept, and it has been used.
    expect(undoButton()).toBeDisabled();

    fireEvent.click(
      screen.getByRole("button", { name: "Move Recent alerts up" })
    );
    expect(order()).toEqual(["stats", "alerts", "volume", "hot_contracts"]);

    fireEvent.click(undoButton());
    expect(order()).toEqual(DEFAULT_ORDER);
    expect(stored()).toEqual(DEFAULT_ORDER);
  });

  it("keeps the restored order without duplicates after a reload", () => {
    const first = render(<DashboardGrid />);
    fireEvent.click(
      screen.getByRole("button", { name: "Move Network stats down" })
    );
    fireEvent.click(
      screen.getByRole("button", { name: "Remove Hot contracts" })
    );
    expect(order()).toEqual(["volume", "stats", "alerts"]);

    fireEvent.click(undoButton());
    expect(order()).toEqual(["volume", "stats", "alerts", "hot_contracts"]);
    first.unmount();

    render(<DashboardGrid />);
    const reloaded = order();
    expect(reloaded).toEqual(["volume", "stats", "alerts", "hot_contracts"]);
    expect(new Set(reloaded).size).toBe(reloaded.length);
    // A fresh page has no edit to undo.
    expect(undoButton()).toBeDisabled();
  });

  it("undoes a drag-and-drop reorder", () => {
    render(<DashboardGrid />);
    fireEvent.dragStart(screen.getByTestId("widget-hot_contracts"));
    fireEvent.drop(screen.getByTestId("widget-stats"));
    expect(order()).toEqual(["hot_contracts", "stats", "volume", "alerts"]);

    fireEvent.click(undoButton());
    expect(order()).toEqual(DEFAULT_ORDER);
    expect(stored()).toEqual(DEFAULT_ORDER);
  });

  it("does not record a no-op as an edit", () => {
    render(<DashboardGrid />);
    fireEvent.click(
      screen.getByRole("button", { name: "Remove Recent alerts" })
    );
    // Dropping a widget on itself changes nothing...
    fireEvent.dragStart(screen.getByTestId("widget-stats"));
    fireEvent.drop(screen.getByTestId("widget-stats"));
    expect(order()).toEqual(["stats", "volume", "hot_contracts"]);

    // ...so undo still reverts the removal, the last real edit.
    fireEvent.click(undoButton());
    expect(order()).toEqual(DEFAULT_ORDER);
  });

  it("drops an invalid stored layout's bad entries before it can be restored", () => {
    window.localStorage.setItem(
      DASHBOARD_STORAGE_KEY,
      JSON.stringify([
        { id: "alerts", span: 1 },
        { id: "alerts", span: 1 },
        { id: "unknown", span: 1 },
        { id: "stats", span: 2 },
      ])
    );
    render(<DashboardGrid />);
    expect(order()).toEqual(["alerts", "stats"]);

    fireEvent.click(
      screen.getByRole("button", { name: "Remove Recent alerts" })
    );
    fireEvent.click(undoButton());
    expect(order()).toEqual(["alerts", "stats"]);
    expect(stored()).toEqual(["alerts", "stats"]);
  });
});
