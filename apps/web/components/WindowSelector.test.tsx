/**
 * Tests for apps/web/components/WindowSelector.tsx (issue #627).
 */

// Registers jest-dom matchers with vitest, including their types.
import "@testing-library/jest-dom/vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { WindowSelector } from "./WindowSelector";
import type { TimeWindow } from "@/lib/types";

afterEach(() => {
  cleanup();
});

describe("WindowSelector", () => {
  it("renders every window by default", () => {
    render(<WindowSelector selected="7d" onChange={() => {}} />);

    for (const label of ["24h", "7d", "30d", "All"]) {
      expect(screen.getByRole("button", { name: label })).toBeVisible();
    }
  });

  it("calls onChange with the clicked window's value", () => {
    const onChange = vi.fn<(window: TimeWindow) => void>();
    render(<WindowSelector selected="7d" onChange={onChange} />);

    fireEvent.click(screen.getByRole("button", { name: "30d" }));
    expect(onChange).toHaveBeenCalledWith("30d");

    // The "All" button reports the sentinel value, not its label.
    fireEvent.click(screen.getByRole("button", { name: "All" }));
    expect(onChange).toHaveBeenLastCalledWith("all");
  });

  it("highlights the selected window", () => {
    render(<WindowSelector selected="30d" onChange={() => {}} />);

    const selected =
      screen.getByRole("button", { name: "30d" }).className ?? "";
    const other = screen.getByRole("button", { name: "24h" }).className ?? "";
    expect(selected).toContain("bg-[var(--color-accent)]");
    expect(other).not.toContain("bg-[var(--color-accent)]");
  });

  it("renders only the requested subset, in the given order", () => {
    render(
      <WindowSelector
        selected="24h"
        onChange={() => {}}
        options={["all", "24h"]}
      />
    );

    expect(screen.getByRole("button", { name: "24h" })).toBeVisible();
    expect(screen.getByRole("button", { name: "All" })).toBeVisible();
    expect(
      screen.queryByRole("button", { name: "7d" })
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: "30d" })
    ).not.toBeInTheDocument();
  });

  it("drops unknown values from the options subset", () => {
    render(
      <WindowSelector
        selected="24h"
        onChange={() => {}}
        options={["24h", "nope" as TimeWindow]}
      />
    );

    expect(screen.getByRole("button", { name: "24h" })).toBeVisible();
    expect(screen.getAllByRole("button")).toHaveLength(1);
  });

  it("renders plain buttons so they are keyboard reachable", () => {
    render(<WindowSelector selected="7d" onChange={() => {}} />);

    for (const button of screen.getAllByRole("button")) {
      expect(button).toHaveAttribute("type", "button");
    }
  });

  describe("Home and End navigation (#989)", () => {
    function press(name: string, key: "Home" | "End") {
      const button = screen.getByRole("button", { name });
      button.focus();
      fireEvent.keyDown(button, { key });
    }

    it("exposes the current choice with aria-pressed", () => {
      render(<WindowSelector selected="7d" onChange={() => {}} />);

      expect(screen.getByRole("group", { name: "Time window" })).toBeVisible();
      expect(screen.getByRole("button", { name: "7d" })).toHaveAttribute(
        "aria-pressed",
        "true"
      );
      for (const label of ["24h", "30d", "All"]) {
        expect(screen.getByRole("button", { name: label })).toHaveAttribute(
          "aria-pressed",
          "false"
        );
      }
    });

    it("Home selects and focuses the first window", () => {
      const onChange = vi.fn<(window: TimeWindow) => void>();
      render(<WindowSelector selected="30d" onChange={onChange} />);

      press("30d", "Home");

      expect(onChange).toHaveBeenCalledTimes(1);
      expect(onChange).toHaveBeenCalledWith("24h");
      expect(screen.getByRole("button", { name: "24h" })).toHaveFocus();
    });

    it("End selects and focuses the last window", () => {
      const onChange = vi.fn<(window: TimeWindow) => void>();
      render(<WindowSelector selected="7d" onChange={onChange} />);

      press("7d", "End");

      expect(onChange).toHaveBeenCalledTimes(1);
      expect(onChange).toHaveBeenCalledWith("all");
      expect(screen.getByRole("button", { name: "All" })).toHaveFocus();
    });

    it("follows the order of a custom options subset", () => {
      const onChange = vi.fn<(window: TimeWindow) => void>();
      const view = (selected: TimeWindow) => (
        <WindowSelector
          selected={selected}
          onChange={onChange}
          options={["30d", "7d", "24h"]}
        />
      );
      const { rerender } = render(view("7d"));

      press("7d", "Home");
      expect(onChange).toHaveBeenLastCalledWith("30d");
      rerender(view("30d"));
      press("30d", "End");
      expect(onChange).toHaveBeenLastCalledWith("24h");
    });

    it("skips disabled windows at both ends", () => {
      const onChange = vi.fn<(window: TimeWindow) => void>();
      const view = (selected: TimeWindow) => (
        <WindowSelector
          selected={selected}
          onChange={onChange}
          disabledOptions={["24h", "all"]}
        />
      );
      const { rerender } = render(view("7d"));

      expect(screen.getByRole("button", { name: "24h" })).toBeDisabled();
      expect(screen.getByRole("button", { name: "All" })).toBeDisabled();

      press("7d", "End");
      expect(onChange).toHaveBeenLastCalledWith("30d");
      expect(screen.getByRole("button", { name: "30d" })).toHaveFocus();

      // The parent owns the selection, so apply it before the next key.
      rerender(view("30d"));
      press("30d", "Home");
      expect(onChange).toHaveBeenLastCalledWith("7d");
      expect(screen.getByRole("button", { name: "7d" })).toHaveFocus();
      expect(onChange).not.toHaveBeenCalledWith("24h");
      expect(onChange).not.toHaveBeenCalledWith("all");
    });

    it("keeps a single available window selected without re-reporting it", () => {
      const onChange = vi.fn<(window: TimeWindow) => void>();
      render(
        <WindowSelector selected="24h" onChange={onChange} options={["24h"]} />
      );

      press("24h", "Home");
      press("24h", "End");

      expect(onChange).not.toHaveBeenCalled();
      expect(screen.getByRole("button", { name: "24h" })).toHaveFocus();
    });

    it("ignores other keys", () => {
      const onChange = vi.fn<(window: TimeWindow) => void>();
      render(<WindowSelector selected="7d" onChange={onChange} />);

      const button = screen.getByRole("button", { name: "7d" });
      fireEvent.keyDown(button, { key: "PageDown" });

      expect(onChange).not.toHaveBeenCalled();
    });
  });
});
