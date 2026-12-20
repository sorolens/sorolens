/**
 * Tests for apps/web/components/HealthScoreCard.tsx (issue #627).
 *
 * The card fetches its score on mount; the API call is mocked so each test
 * drives one branch of the render state machine.
 */

// Registers jest-dom matchers with vitest, including their types.
import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { HealthScoreCard } from "./HealthScoreCard";
import type { HealthScoreResponse } from "@/lib/types";

const getContractHealthScore = vi.fn();

vi.mock("@/lib/api", () => ({
  getContractHealthScore: (...args: unknown[]) =>
    getContractHealthScore(...args),
}));

function healthScore(overrides: Partial<HealthScoreResponse> = {}) {
  return {
    contract_id: "CAVRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C3VRQGH5C33",
    score: 92,
    components: {
      uptime: 99,
      error_rate: 95,
      performance: 88,
      storage_ttl: 90,
    },
    computed_at: "2026-07-03T08:00:00Z",
    ...overrides,
  } as HealthScoreResponse;
}

beforeEach(() => {
  vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  cleanup();
  getContractHealthScore.mockReset();
  vi.restoreAllMocks();
});

describe("HealthScoreCard", () => {
  it("renders nothing while the score is still loading", () => {
    getContractHealthScore.mockReturnValue(new Promise(() => {}));
    const { container } = render(<HealthScoreCard contractId="C1" />);

    expect(container).toBeEmptyDOMElement();
  });

  it("requests the score for the given contract", () => {
    getContractHealthScore.mockReturnValue(new Promise(() => {}));
    render(<HealthScoreCard contractId="C1" />);

    expect(getContractHealthScore).toHaveBeenCalledWith("C1", 168);
  });

  it("renders the score and component breakdown, collapsed at first", async () => {
    getContractHealthScore.mockResolvedValue(healthScore());
    render(<HealthScoreCard contractId="C1" />);

    expect(await screen.findByText("Health Score")).toBeVisible();
    expect(screen.getByText("92")).toBeVisible();
    expect(screen.getByText("/100")).toBeVisible();
    for (const label of [
      "Uptime",
      "Error rate",
      "Performance",
      "Storage TTL",
    ]) {
      expect(screen.getByText(label)).toBeVisible();
    }

    const toggle = screen.getByRole("button");
    expect(toggle).toHaveAttribute("aria-expanded", "false");
    expect(screen.getByText("Show component breakdown")).toBeVisible();

    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "true");
    expect(screen.getByText("Hide component breakdown")).toBeVisible();

    fireEvent.click(toggle);
    expect(toggle).toHaveAttribute("aria-expanded", "false");
  });

  it("marks a safe score with the safe border colour", async () => {
    getContractHealthScore.mockResolvedValue(healthScore({ score: 80 }));
    render(<HealthScoreCard contractId="C1" />);

    const header = (await screen.findByText("Health Score"))
      .parentElement as HTMLElement;
    expect(header.style.borderColor).toBe("var(--color-safe)");
  });

  it("marks a middling score with the warning border colour", async () => {
    getContractHealthScore.mockResolvedValue(healthScore({ score: 60 }));
    render(<HealthScoreCard contractId="C1" />);

    const header = (await screen.findByText("Health Score"))
      .parentElement as HTMLElement;
    expect(header.style.borderColor).toBe("var(--color-warning)");
  });

  it("marks a low score with the danger border colour", async () => {
    getContractHealthScore.mockResolvedValue(healthScore({ score: 10 }));
    render(<HealthScoreCard contractId="C1" />);

    const header = (await screen.findByText("Health Score"))
      .parentElement as HTMLElement;
    expect(header.style.borderColor).toBe("var(--color-danger)");
  });

  it("reports a not-yet-computed score as such", async () => {
    getContractHealthScore.mockRejectedValue(
      new Error("health score not found")
    );
    render(<HealthScoreCard contractId="C1" />);

    expect(
      await screen.findByText("Health score: Not yet computed")
    ).toBeVisible();
  });

  it("reports other failures as unavailable", async () => {
    getContractHealthScore.mockRejectedValue(new Error("boom"));
    render(<HealthScoreCard contractId="C1" />);

    expect(await screen.findByText("Health score: Unavailable")).toBeVisible();
  });

  it("reports a payload without components as unavailable", async () => {
    getContractHealthScore.mockResolvedValue({
      contract_id: "C1",
      score: 92,
      computed_at: "2026-07-03T08:00:00Z",
    });
    render(<HealthScoreCard contractId="C1" />);

    expect(await screen.findByText("Health score: Unavailable")).toBeVisible();
  });

  it("re-fetches when the contract changes", () => {
    getContractHealthScore.mockReturnValue(new Promise(() => {}));
    const { rerender } = render(<HealthScoreCard contractId="C1" />);
    rerender(<HealthScoreCard contractId="C2" />);

    expect(getContractHealthScore).toHaveBeenLastCalledWith("C2", 168);
  });

  it("ignores a score that resolves after unmount", async () => {
    let resolveScore: (value: HealthScoreResponse) => void = () => {};
    getContractHealthScore.mockReturnValue(
      new Promise<HealthScoreResponse>((resolve) => {
        resolveScore = resolve;
      })
    );
    const { unmount } = render(<HealthScoreCard contractId="C1" />);
    unmount();

    // Must not throw or set state on the unmounted component.
    await act(async () => {
      resolveScore(healthScore());
    });
    expect(screen.queryByText("Health Score")).not.toBeInTheDocument();
  });
});

it("shows the weighted uptime contribution when the breakdown opens", async () => {
  const score = healthScore();
  getContractHealthScore.mockResolvedValue({
    ...score,
    components: { ...score.components, uptime: 95 },
  });
  render(<HealthScoreCard contractId="C1" />);

  const toggle = await screen.findByRole("button", {
    name: /show component breakdown/i,
  });
  expect(screen.queryByText("38 of 40 points")).toBeNull();

  fireEvent.click(toggle);

  expect(screen.getByText("38 of 40 points")).toBeVisible();
  expect(screen.getByLabelText("Uptime component score")).toHaveAttribute(
    "value",
    "95"
  );
});

it("explains when uptime data is missing", async () => {
  const score = healthScore();
  getContractHealthScore.mockResolvedValue({
    ...score,
    components: { ...score.components, uptime: undefined },
  });
  render(<HealthScoreCard contractId="C1" />);

  fireEvent.click(
    await screen.findByRole("button", { name: /show component breakdown/i })
  );

  expect(screen.getByText("Component data unavailable.")).toBeVisible();
  expect(
    screen.getByText(
      /not yet measured — unlike a 0 score, no failing checks were recorded/i
    )
  ).toBeVisible();
  expect(screen.queryByLabelText("Uptime component score")).toBeNull();
});

it("renders missing, zero, and positive components with distinct accessible text", async () => {
  const score = healthScore({
    score: 52,
    components: {
      uptime: undefined as unknown as number,
      error_rate: 0,
      performance: 88,
      storage_ttl: 90,
    },
  });
  getContractHealthScore.mockResolvedValue(score);
  render(<HealthScoreCard contractId="C1" />);

  expect(await screen.findByLabelText("Uptime unavailable")).toHaveTextContent(
    "Unavailable"
  );
  expect(screen.getByLabelText("Error rate score 0")).toHaveTextContent("0");
  expect(screen.getByLabelText("Performance score 88")).toHaveTextContent(
    "88"
  );

  fireEvent.click(
    screen.getByRole("button", { name: /show component breakdown/i })
  );

  expect(screen.getByText("Component data unavailable.")).toBeVisible();
  expect(screen.queryByLabelText("Uptime component score")).toBeNull();
  expect(screen.getByLabelText("Error rate component score")).toHaveAttribute(
    "value",
    "0"
  );
  expect(screen.getByText("0 of 25 points")).toBeVisible();
  expect(screen.getByLabelText("Performance component score")).toHaveAttribute(
    "value",
    "88"
  );
  expect(screen.getByText("17.6 of 20 points")).toBeVisible();
  expect(screen.getByText("52")).toBeVisible();
});
