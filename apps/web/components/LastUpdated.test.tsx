/**
 * Tests for apps/web/components/LastUpdated.tsx, the footer timestamp that
 * most dashboard pages show, plus a check that the (app) layout renders it.
 */

import { act, cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { LocaleProvider } from "@/lib/i18n";
import { recordLastUpdated, resetLastUpdated } from "@/lib/lastUpdated";
import { LastUpdated } from "./LastUpdated";

vi.mock("next/link", () => ({
  default: ({
    children,
    href,
  }: {
    children: React.ReactNode;
    href: string;
  }) => <a href={href}>{children}</a>,
}));

vi.mock("@/components/NetworkSelector", () => ({
  NetworkSelector: () => <div data-testid="network-selector" />,
}));

vi.mock("@/components/ThemeToggle", () => ({
  ThemeToggle: () => <div data-testid="theme-toggle" />,
}));

vi.mock("@/components/CmdkSearch", () => ({
  CmdkSearch: () => null,
}));

vi.mock("@/components/AppShortcuts", () => ({
  AppShortcuts: () => null,
}));

describe("LastUpdated", () => {
  beforeEach(() => {
    resetLastUpdated();
    localStorage.clear();
  });

  afterEach(() => {
    cleanup();
    resetLastUpdated();
    localStorage.clear();
    vi.useRealTimers();
  });

  it("shows a placeholder before any data has been fetched", () => {
    render(<LastUpdated />);
    const el = screen.getByTestId("last-updated");
    expect(el.dataset.state).toBe("pending");
    expect(el.textContent).toContain("Last updated");
    expect(el.querySelector("time")).toBeNull();
    expect(el.textContent).not.toContain("Invalid Date");
  });

  it("shows the fetch time, relative age, and resource once data arrives", () => {
    render(<LastUpdated />);

    const at = Date.now();
    act(() => {
      recordLastUpdated("watchdog", at);
    });

    const el = screen.getByTestId("last-updated");
    expect(el.dataset.state).toBe("ready");
    expect(el.textContent).toContain("watchdog");
    expect(el.textContent).toContain("just now");
    expect(el.querySelector("time")?.getAttribute("datetime")).toBe(
      new Date(at).toISOString()
    );
  });

  it("advances the timestamp after each later fetch", () => {
    render(<LastUpdated />);

    const first = Date.now() - 5 * 60_000;
    act(() => {
      recordLastUpdated("contracts", first);
    });
    expect(
      screen
        .getByTestId("last-updated")
        .querySelector("time")
        ?.getAttribute("datetime")
    ).toBe(new Date(first).toISOString());

    const second = first + 60_000;
    act(() => {
      recordLastUpdated("watchlist", second);
    });

    const el = screen.getByTestId("last-updated");
    expect(el.textContent).toContain("watchlist");
    expect(el.querySelector("time")?.getAttribute("datetime")).toBe(
      new Date(second).toISOString()
    );
  });

  it("shows the absolute timestamp using the selected locale preference", async () => {
    localStorage.setItem("sorolens_locale", "es");
    const at = Date.UTC(2026, 0, 2, 3, 4, 5);
    render(
      <LocaleProvider>
        <LastUpdated />
      </LocaleProvider>
    );

    act(() => {
      recordLastUpdated("watchdog", at);
    });

    const time = screen.getByTestId("last-updated").querySelector("time");
    const expected = new Intl.DateTimeFormat("es", {
      dateStyle: "medium",
      timeStyle: "medium",
      timeZone: "UTC",
    }).format(new Date(at));

    expect(time?.getAttribute("datetime")).toBe(new Date(at).toISOString());
    await waitFor(() => expect(time?.textContent).toBe(expected));
  });

  it("keeps the fixed timestamp exact while the relative label advances", () => {
    const at = Date.UTC(2026, 0, 2, 3, 4, 5);
    vi.useFakeTimers();
    vi.setSystemTime(at);

    render(<LastUpdated />);
    act(() => {
      recordLastUpdated("watchdog", at);
    });

    const el = screen.getByTestId("last-updated");
    const time = el.querySelector("time");
    expect(el.textContent).toContain("just now");
    const exactIso = new Date(at).toISOString();
    const exactLabel = time?.textContent;
    expect(time?.getAttribute("datetime")).toBe(exactIso);

    act(() => {
      vi.advanceTimersByTime(5 * 60_000);
    });

    expect(el.textContent).toContain("5m ago");
    expect(time?.getAttribute("datetime")).toBe(exactIso);
    expect(time?.textContent).toBe(exactLabel);
  });

  it.each([Number.NaN, Number.POSITIVE_INFINITY, Number.MAX_VALUE])(
    "renders no invalid date for unusable timestamp %s",
    (invalid) => {
      render(<LastUpdated />);
      act(() => {
        recordLastUpdated("watchdog", invalid);
      });

      const el = screen.getByTestId("last-updated");
      expect(el.dataset.state).toBe("pending");
      expect(el.querySelector("time")).toBeNull();
      expect(el.textContent).toContain("Last updated");
      expect(el.textContent).not.toContain("Invalid Date");
    }
  );
});

describe("AppLayout footer", () => {
  afterEach(() => {
    cleanup();
    resetLastUpdated();
  });

  it("renders the last updated footer on every dashboard page", async () => {
    const { default: AppLayout } = await import("@/app/(app)/layout");
    render(
      <AppLayout>
        <p>page content</p>
      </AppLayout>
    );

    const footer = screen.getByRole("contentinfo");
    expect(footer.textContent).toContain("Last updated");
  });
});
