/*! Apache-2.0. Adapted from sorolens/sorolens-sdk #48 by slegarraga. Modified for the monorepo SDK. See THIRD_PARTY.md. */
import type { SorolensClient } from "./client.js";

type QueuedResponse<TResult> =
  | { kind: "resolve"; value: TResult }
  | { kind: "reject"; error: unknown };

/**
 * A queued, per-method mock handle. Responses are consumed first-in-first-out
 * via the `mockResolvedValueOnce` / `mockRejectedValueOnce` helpers; once the
 * queue is empty, the last `mockImplementation` (if any) answers instead.
 * Every invocation records its arguments in {@link calls} for assertions.
 */
export class QueuedMockMethod<TArgs extends unknown[], TResult> {
  private readonly name: string;
  private readonly queue: QueuedResponse<TResult>[] = [];
  private implementation?: ((...args: TArgs) => Promise<TResult>) | undefined;

  /** Arguments captured from every invocation, oldest first. */
  readonly calls: TArgs[] = [];

  constructor(name: string) {
    this.name = name;
  }

  /** Queue one resolved value; consumed before any persistent implementation. */
  mockResolvedValueOnce(value: TResult): this {
    this.queue.push({ kind: "resolve", value });
    return this;
  }

  /** Queue one thrown error; consumed before any persistent implementation. */
  mockRejectedValueOnce(error: unknown): this {
    this.queue.push({ kind: "reject", error });
    return this;
  }

  /**
   * Answer every call not covered by a queued response. Passing no argument
   * clears the current implementation.
   */
  mockImplementation(fn?: (...args: TArgs) => Promise<TResult>): this {
    this.implementation = fn;
    return this;
  }

  /** Forget queued responses, recorded calls, and any implementation. */
  reset(): this {
    this.queue.length = 0;
    this.calls.length = 0;
    this.implementation = undefined;
    return this;
  }

  async invoke(...args: TArgs): Promise<TResult> {
    this.calls.push(args);

    const next = this.queue.shift();
    if (next) {
      if (next.kind === "reject") {
        throw next.error;
      }
      return next.value;
    }

    if (this.implementation) {
      return this.implementation(...args);
    }

    throw new Error(
      `MockSorolensClient.${this.name}: no response queued for call #${this.calls.length}. ` +
        "Queue one with .mockResolvedValueOnce() / .mockRejectedValueOnce(), or set a default with .mockImplementation()."
    );
  }
}

type Method = "globalStats" | "getContract" | "getContractStats" | "listContracts" | "listEvents" | "listInvocations" | "get";

function queue<K extends Method>(name: K) {
  return new QueuedMockMethod<Parameters<SorolensClient[K]>, Awaited<ReturnType<SorolensClient[K]>>>(name);
}

/** Offline client for single-request methods. Aliases share their primary queue. */
export class MockSorolensClient implements Pick<SorolensClient, Method | "getGlobalStats" | "listContractEvents" | "listContractInvocations"> {
  readonly mockGlobalStats = queue("globalStats");
  readonly globalStats = this.mockGlobalStats.invoke.bind(this.mockGlobalStats);

  readonly mockGetContract = queue("getContract");
  readonly getContract = this.mockGetContract.invoke.bind(this.mockGetContract);

  readonly mockGetContractStats = queue("getContractStats");
  readonly getContractStats = this.mockGetContractStats.invoke.bind(this.mockGetContractStats);

  readonly mockListContracts = queue("listContracts");
  readonly listContracts = this.mockListContracts.invoke.bind(this.mockListContracts);

  readonly mockListEvents = queue("listEvents");
  readonly listEvents = this.mockListEvents.invoke.bind(this.mockListEvents);

  readonly mockListInvocations = queue("listInvocations");
  readonly listInvocations = this.mockListInvocations.invoke.bind(this.mockListInvocations);

  readonly mockGet = queue("get");
  readonly get = this.mockGet.invoke.bind(this.mockGet);

  readonly getGlobalStats = this.globalStats;
  readonly listContractEvents = this.listEvents;
  readonly listContractInvocations = this.listInvocations;

  reset(): this {
    for (const handle of Object.values(this)) {
      if (handle instanceof QueuedMockMethod) handle.reset();
    }
    return this;
  }
}
