import "@testing-library/jest-dom/vitest";
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
} from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { CallTracePanel } from "./CallTracePanel";
import type { TraceResponse } from "@/lib/types";

const { getTrace } = vi.hoisted(() => ({ getTrace: vi.fn() }));
vi.mock("@/lib/api", async (original) => ({
  ...(await original<typeof import("@/lib/api")>()),
  getInvocationTrace: getTrace,
}));
vi.mock("@sorolens/ui", () => ({
  MonoId: ({ value }: { value: string }) => <span>{value}</span>,
}));
vi.mock("./TraceFlameGraph", () => ({
  TraceFlameGraph: ({ root }: { root: { function_name: string } }) => (
    <div>{root.function_name}</div>
  ),
}));

const A = "a".repeat(64),
  B = "b".repeat(64);
function trace(hash: string): TraceResponse {
  return {
    tx_hash: hash,
    ledger: 1,
    edge_count: 0,
    has_edges: false,
    truncated: false,
    root: {
      span_id: hash,
      function_name: `trace-${hash[0]}`,
      cpu: 0,
      mem: 0,
      fee_share: 0,
      depth: 0,
      children: [],
    },
  };
}
function deferred() {
  let resolve!: (value: TraceResponse) => void, reject!: (error: Error) => void;
  const promise = new Promise<TraceResponse>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}
function submit(hash: string) {
  const input = screen.getByLabelText("Transaction hash");
  fireEvent.change(input, { target: { value: hash } });
  fireEvent.submit(input.closest("form")!);
}
beforeEach(() => getTrace.mockReset());
afterEach(cleanup);

it.each(["resolve", "reject"] as const)(
  "keeps the latest trace when an older lookup %ss last",
  async (outcome) => {
    const first = deferred(),
      second = deferred();
    getTrace
      .mockReturnValueOnce(first.promise)
      .mockReturnValueOnce(second.promise);
    render(<CallTracePanel />);
    submit(A);
    submit(A.toUpperCase());
    expect(getTrace).toHaveBeenCalledTimes(1);
    submit(B);
    expect(getTrace).toHaveBeenCalledTimes(2);
    await act(async () => second.resolve(trace(B)));
    expect(screen.getByText(B)).toBeVisible();
    expect(screen.getByText("trace-b")).toBeVisible();
    await act(async () => {
      if (outcome === "resolve") first.resolve(trace(A));
      else first.reject(new Error("old failure"));
    });
    expect(screen.getByText(B)).toBeVisible();
    expect(screen.getByText("trace-b")).toBeVisible();
    expect(screen.queryByText("trace-a")).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Load trace" })).toBeEnabled();
  }
);

it("leaves the latest request loading until it completes and keeps its error", async () => {
  const first = deferred(),
    second = deferred();
  getTrace
    .mockReturnValueOnce(first.promise)
    .mockReturnValueOnce(second.promise);
  render(<CallTracePanel initialTxHash={A} />);
  submit(B);
  await act(async () => first.resolve(trace(A)));
  expect(screen.getByRole("button", { name: "Loading..." })).toBeDisabled();
  expect(screen.queryByText("trace-a")).not.toBeInTheDocument();
  await act(async () => second.reject(new Error("latest failure")));
  expect(screen.getByRole("alert")).toHaveTextContent(
    "Could not load the call trace"
  );
  expect(screen.queryByRole("status")).not.toBeInTheDocument();
});

it("ignores a pending response after unmount", async () => {
  const pending = deferred();
  getTrace.mockReturnValue(pending.promise);
  const { unmount } = render(<CallTracePanel initialTxHash={A} />);
  unmount();
  await act(async () => pending.resolve(trace(A)));
  expect(screen.queryByText("trace-a")).not.toBeInTheDocument();
});
