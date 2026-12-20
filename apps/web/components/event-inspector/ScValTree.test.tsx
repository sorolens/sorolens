import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ScValTree } from "./ScValTree";
import type { DecodedScVal } from "@sorolens/xdr";

describe("ScValTree", () => {
  const writeText = vi.fn().mockResolvedValue(undefined);

  beforeEach(() => {
    writeText.mockClear();
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
  });

  afterEach(() => {
    cleanup();
    vi.restoreAllMocks();
  });

  it("renders a decoded symbol node with type badge and value", () => {
    const symbolVal: DecodedScVal = {
      type: "symbol",
      value: "transfer",
      human: "transfer",
    };

    render(
      <ScValTree label="topics[0]" decoded={symbolVal} path="topics[0]" />
    );

    expect(screen.getByText("topics[0]:")).toBeInTheDocument();
    expect(screen.getByText("symbol")).toBeInTheDocument();
    expect(screen.getByText("transfer")).toBeInTheDocument();
  });

  it("decodes valid XDR and displays the tree", () => {
    // "AAAADwAAAAhUcmFuc2Zlcg==" is Soroban ScVal symbol "Transfer"
    const xdr = "AAAADwAAAAhUcmFuc2Zlcg==";

    render(<ScValTree label="Topic" xdr={xdr} path="topics[0]" />);

    expect(screen.getByText("Topic:")).toBeInTheDocument();
    expect(screen.getByText("symbol")).toBeInTheDocument();
    expect(screen.getByText("Transfer")).toBeInTheDocument();
  });

  it("renders vector nodes with expandable children", () => {
    const vecVal: DecodedScVal = {
      type: "vec",
      value: [
        { type: "symbol", value: "item1", human: "item1" },
        { type: "u32", value: 42, human: "42" },
      ],
      human: "[item1, 42]",
    };

    render(
      <ScValTree
        label="items"
        decoded={vecVal}
        path="value.items"
        defaultExpanded={true}
      />
    );

    expect(screen.getByText("items:")).toBeInTheDocument();
    expect(screen.getByText("vec")).toBeInTheDocument();
    expect(screen.getByText("[0]:")).toBeInTheDocument();
    expect(screen.getByText("[1]:")).toBeInTheDocument();
    expect(screen.getByText("item1")).toBeInTheDocument();
    expect(screen.getByText("42")).toBeInTheDocument();

    // Click vector header to collapse
    const containerHeader = screen.getByText("items:").parentElement!;
    fireEvent.click(containerHeader);

    // After collapse, children are hidden
    expect(screen.queryByText("[0]:")).not.toBeInTheDocument();
  });

  it("renders map entries with keys and values", () => {
    const mapVal: DecodedScVal = {
      type: "map",
      value: [
        {
          key: { type: "symbol", value: "sender", human: "sender" },
          value: { type: "address", value: "GB...", human: "GB..." },
        },
      ],
      human: "{sender: GB...}",
    };

    render(
      <ScValTree
        label="payload"
        decoded={mapVal}
        path="value"
        defaultExpanded={true}
      />
    );

    expect(screen.getByText("payload:")).toBeInTheDocument();
    expect(screen.getByText("map")).toBeInTheDocument();
    expect(screen.getByText("key:")).toBeInTheDocument();
    expect(screen.getByText("sender")).toBeInTheDocument();
    expect(screen.getByText("value:")).toBeInTheDocument();
    expect(screen.getByText("GB...")).toBeInTheDocument();
  });

  it("copies path and value to clipboard", async () => {
    const primitiveVal: DecodedScVal = {
      type: "u64",
      value: 123456789,
      human: "123456789",
    };

    render(
      <ScValTree label="amount" decoded={primitiveVal} path="value.amount" />
    );

    const copyPathBtn = screen.getByTitle("Copy path: value.amount");
    fireEvent.click(copyPathBtn);
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("value.amount"));

    writeText.mockClear();
    const copyValBtn = screen.getByTitle("Copy value");
    fireEvent.click(copyValBtn);
    await waitFor(() => expect(writeText).toHaveBeenCalledWith("123456789"));
  });

  it("handles decode errors gracefully with error banner and raw copy", async () => {
    render(
      <ScValTree
        label="corrupt"
        xdr="THIS_IS_NOT_VALID_XDR_DATA!!!"
        path="topics[0]"
      />
    );

    expect(screen.getByText("corrupt:")).toBeInTheDocument();
    expect(screen.getByText("Decode Error")).toBeInTheDocument();
    expect(
      screen.getByText(/Failed to decode ScVal XDR payload/i)
    ).toBeInTheDocument();

    const copyRawBtn = screen.getByRole("button", { name: "Copy Raw XDR" });
    fireEvent.click(copyRawBtn);
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith("THIS_IS_NOT_VALID_XDR_DATA!!!")
    );
  });
});

// Issue #970: local search over keys and scalar values.
describe("ScValTree search (#970)", () => {
  afterEach(cleanup);

  const sym = (v: string): DecodedScVal => ({
    type: "symbol",
    value: v,
    human: v,
  });
  const addr = (v: string): DecodedScVal => ({
    type: "address",
    value: v,
    human: v,
  });
  const ACCOUNT = "GACCOUNTAAAA";

  // payload: { from: ACCOUNT, to: ACCOUNT, memo: [ "note", { owner: ACCOUNT } ] }
  const payload: DecodedScVal = {
    type: "map",
    human: "{...}",
    value: [
      { key: sym("from"), value: addr(ACCOUNT) },
      { key: sym("to"), value: addr(ACCOUNT) },
      {
        key: sym("memo"),
        value: {
          type: "vec",
          human: "[...]",
          value: [
            sym("note"),
            {
              type: "map",
              human: "{...}",
              value: [{ key: sym("owner"), value: addr(ACCOUNT) }],
            },
          ],
        },
      },
    ],
  };

  const MEMO = "value[2].value";
  const INNER = "value[2].value[1]";

  function renderTree() {
    render(<ScValTree label="payload" decoded={payload} path="value" />);
  }

  const search = (text: string) =>
    fireEvent.change(
      screen.getByRole("searchbox", { name: "Search payload" }),
      {
        target: { value: text },
      }
    );
  const activePath = () =>
    document
      .querySelector('[aria-current="true"]')
      ?.closest("[data-testid^='scval-node-']")
      ?.getAttribute("data-testid")
      ?.replace("scval-node-", "");
  const isOpen = (path: string) =>
    screen
      .getByTestId(`scval-node-${path}`)
      .querySelector(":scope > div + div") !== null;
  const toggle = (path: string) =>
    fireEvent.click(
      screen.getByTestId(`scval-node-${path}`).firstElementChild as HTMLElement
    );

  it("reaches two identical values at separate paths independently", () => {
    renderTree();
    search(ACCOUNT);

    expect(screen.getByText("1 of 3")).toBeInTheDocument();
    expect(activePath()).toBe("value[0].value");

    fireEvent.click(screen.getByRole("button", { name: "Next match" }));
    expect(screen.getByText("2 of 3")).toBeInTheDocument();
    expect(activePath()).toBe("value[1].value");

    // The third copy sits inside two collapsed containers, which open for it.
    fireEvent.click(screen.getByRole("button", { name: "Next match" }));
    expect(activePath()).toBe(`${INNER}[0].value`);
    expect(isOpen(MEMO)).toBe(true);
    expect(isOpen(INNER)).toBe(true);

    // Wraps both ways.
    fireEvent.click(screen.getByRole("button", { name: "Next match" }));
    expect(activePath()).toBe("value[0].value");
    fireEvent.click(screen.getByRole("button", { name: "Previous match" }));
    expect(activePath()).toBe(`${INNER}[0].value`);

    // Only one node is active at a time; the others are marked as matches.
    expect(document.querySelectorAll('[data-match="active"]')).toHaveLength(1);
    expect(document.querySelectorAll('[data-match="match"]')).toHaveLength(2);
  });

  it("matches map keys as well as values", () => {
    renderTree();
    search("OWNER");

    expect(screen.getByText("1 of 1")).toBeInTheDocument();
    expect(activePath()).toBe(`${INNER}[0].key`);
  });

  it("restores the manual expansion state when the query is cleared", () => {
    renderTree();
    // By hand: open the memo vec, leave its inner map closed.
    toggle(MEMO);
    expect(isOpen(MEMO)).toBe(true);
    expect(isOpen(INNER)).toBe(false);

    search("owner");
    expect(isOpen(INNER)).toBe(true);

    search("");
    expect(isOpen("value")).toBe(true);
    expect(isOpen(MEMO)).toBe(true);
    expect(isOpen(INNER)).toBe(false);
    expect(document.querySelector("[data-match]")).toBeNull();
  });

  it("re-collapses a container the user had closed before searching", () => {
    renderTree();
    toggle("value");
    expect(isOpen("value")).toBe(false);

    search(ACCOUNT);
    expect(isOpen("value")).toBe(true);

    search("");
    expect(isOpen("value")).toBe(false);
  });

  it("reports no matches and disables stepping", () => {
    renderTree();
    search("nothing-like-this");

    expect(screen.getByText("No matches")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Next match" })).toBeDisabled();
    expect(
      screen.getByRole("button", { name: "Previous match" })
    ).toBeDisabled();
  });
});
