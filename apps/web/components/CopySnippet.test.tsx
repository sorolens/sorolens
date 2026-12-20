/**
 * Regression tests for issue #971: when the clipboard write fails (rejected
 * promise) or the Clipboard API is unavailable, CopySnippet must offer a
 * manual text-selection fallback that preserves the snippet's whitespace, and
 * a later successful write must clear the error and hide the fallback.
 */
import * as matchers from "@testing-library/jest-dom/matchers";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CopySnippet } from "./CopySnippet";

expect.extend(matchers);

/** Snippet with indentation and blank lines that must survive verbatim. */
const CODE = "sorolens track CABC\\\n  --network testnet\n\n  --tail";

const originalClipboard = Object.getOwnPropertyDescriptor(
  navigator,
  "clipboard"
);

function mockClipboard(writeText?: ReturnType<typeof vi.fn>) {
  Object.defineProperty(navigator, "clipboard", {
    value: writeText ? { writeText } : undefined,
    configurable: true,
    writable: true,
  });
}

afterEach(() => {
  cleanup();
  if (originalClipboard) {
    Object.defineProperty(navigator, "clipboard", originalClipboard);
  } else {
    Reflect.deleteProperty(navigator, "clipboard");
  }
});

function copyButton() {
  return screen.getByRole("button", { name: /copy command/i });
}

describe("CopySnippet clipboard fallback", () => {
  it("copies successfully and announces completion with no fallback", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    mockClipboard(writeText);
    render(<CopySnippet code={CODE} label="command" language="bash" />);

    fireEvent.click(copyButton());

    expect(await screen.findByText("Copied")).toBeInTheDocument();
    expect(writeText).toHaveBeenCalledWith(CODE);
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(
      screen.queryByLabelText(/copy it manually/i)
    ).not.toBeInTheDocument();
  });

  it("shows a whitespace-preserving fallback when the write is rejected", async () => {
    const writeText = vi.fn().mockRejectedValue(new Error("denied"));
    mockClipboard(writeText);
    render(<CopySnippet code={CODE} label="command" language="bash" />);

    fireEvent.click(copyButton());

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Could not copy to the clipboard."
    );
    const fallback = screen.getByLabelText(
      /copy it manually/i
    ) as HTMLTextAreaElement;
    expect(fallback.value).toBe(CODE);
    // Success is only announced after a completed write, never on failure.
    expect(screen.queryByText("Copied")).not.toBeInTheDocument();
  });

  it("offers the fallback when the Clipboard API is unavailable", async () => {
    mockClipboard(undefined);
    render(<CopySnippet code={CODE} label="command" language="bash" />);

    fireEvent.click(copyButton());

    expect(await screen.findByRole("alert")).toBeInTheDocument();
    const fallback = screen.getByLabelText(
      /copy it manually/i
    ) as HTMLTextAreaElement;
    expect(fallback.value).toBe(CODE);
  });

  it("clears the error and hides the fallback after a successful retry", async () => {
    const writeText = vi
      .fn()
      .mockRejectedValueOnce(new Error("denied"))
      .mockResolvedValue(undefined);
    mockClipboard(writeText);
    render(<CopySnippet code={CODE} label="command" language="bash" />);

    fireEvent.click(copyButton());
    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expect(
      screen.getByLabelText(/copy it manually/i)
    ).toBeInTheDocument();

    fireEvent.click(copyButton());

    expect(await screen.findByText("Copied")).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(
      screen.queryByLabelText(/copy it manually/i)
    ).not.toBeInTheDocument();
    expect(writeText).toHaveBeenCalledTimes(2);
  });
});
