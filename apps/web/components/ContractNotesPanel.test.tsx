import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { ContractNotesPanel } from "./ContractNotesPanel";

const api = vi.hoisted(() => ({ update: vi.fn() }));
vi.mock("@/lib/useSession", () => ({ useSessionUserId: () => "author" }));
vi.mock("@/lib/api", async (original) => ({
  ...(await original<typeof import("@/lib/api")>()),
  listContractNotes: async () => ({
    notes: [
      {
        id: "note",
        contract_id: "contract",
        author: "author",
        body: "Original",
        created_at: "2026-07-01T00:00:00Z",
        updated_at: "2026-07-01T00:00:00Z",
      },
    ],
  }),
  updateContractNote: (...args: unknown[]) => api.update(...args),
}));
afterEach(cleanup);

it("keeps unsaved edits when the real panel receives an API rejection", async () => {
  api.update.mockRejectedValueOnce(new Error("Server unavailable"));
  render(<ContractNotesPanel contractId="contract" />);
  fireEvent.click(await screen.findByTestId("note-edit"));
  fireEvent.change(screen.getByTestId("note-edit-input"), {
    target: { value: "My draft" },
  });
  fireEvent.click(screen.getByTestId("note-save"));
  await waitFor(() => expect(screen.getByTestId("note-save")).toBeEnabled());
  expect(screen.getByTestId("note-edit-input")).toHaveValue("My draft");
  expect(screen.getByText("Failed to save the note.")).toBeVisible();
  fireEvent.click(screen.getByTestId("note-cancel"));
  expect(screen.getByRole("dialog")).toBeVisible();
});
