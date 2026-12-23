import { test, expect } from "@playwright/test";
import { CONTRACT_ID, mockApi } from "./helpers";

const diffBody = {
  contract_id: CONTRACT_ID,
  from_ledger: 100,
  to_ledger: 200,
  truncated: false,
  created: [
    {
      key: "e2e_created_storage",
      durability: "persistent",
      live_until_ledger: 1000,
      value: "AAAAAwAAAGQ=",
      value_decoded: 100,
    },
  ],
  changed: [
    {
      key: "e2e_counter",
      durability: "instance",
      old_value_decoded: 1,
      new_value_decoded: 2,
      old_live_until: 0,
      new_live_until: 0,
    },
  ],
  removed: [],
  expired: [
    {
      key: "e2e_session",
      durability: "temporary",
      live_until_ledger: 150,
      value_decoded: "token",
    },
  ],
};

test("storage diff deep link renders created, changed and expired groups", async ({
  page,
}) => {
  await mockApi(page, {
    "/storage/diff": () => ({ status: 200, body: diffBody }),
  });

  await page.goto(`/contracts/${CONTRACT_ID}/storage-diff?from=100&to=200`);

  await expect(
    page.getByRole("heading", { name: "Storage Diff" })
  ).toBeVisible();
  await expect(page.getByLabel("From Ledger:")).toHaveValue("100");
  await expect(page.getByLabel("To Ledger:")).toHaveValue("200");
  await expect(page.getByText("e2e_created_storage")).toBeVisible();
  await expect(page.getByText("e2e_counter")).toBeVisible();
  await expect(page.getByText("e2e_session")).toBeVisible();
  await expect(
    page.getByRole("button", { name: /Created \(1\)/ })
  ).toBeVisible();
  await expect(
    page.getByRole("button", { name: /Expired \(1\)/ })
  ).toBeVisible();
});

test("storage diff shows the API error message", async ({ page }) => {
  await mockApi(page, {
    "/storage/diff": () => ({
      status: 422,
      body: {
        error: {
          code: "INVALID_INPUT",
          message: "from must be less than or equal to to",
          request_id: "e2e",
        },
      },
    }),
  });

  await page.goto(`/contracts/${CONTRACT_ID}/storage-diff?from=100&to=200`);
  await expect(
    page.getByText("from must be less than or equal to to")
  ).toBeVisible();
});
