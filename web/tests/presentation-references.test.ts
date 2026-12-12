// @vitest-environment jsdom
import { expect, it, vi } from "vitest";
import { fileBrowser } from "../src/platform/fileBrowser";

const request = vi.hoisted(() => vi.fn());
vi.mock("@platform/api/client", () => ({ requestApi: request }));

it("uses the presentation service's current references without downloading the deck", async () => {
  const { signal } = new AbortController();
  request
    .mockResolvedValueOnce(
      Response.json({ asset_ids: ["archive", "cover", "cover"] }),
    )
    .mockImplementation(async () => new Response(null, { status: 206 }));
  const page = await fileBrowser.browse({ projectId: "deck" }, signal);
  expect(page.items.map((file) => file.id)).toEqual(["archive", "cover"]);
  expect(request.mock.calls.map(([path]) => path)).toEqual([
    "/v1/app/file-projects/deck/references",
    "/v1/files/archive/content",
    "/v1/files/cover/content",
  ]);
  expect(request.mock.calls.every(([, init]) => init.signal === signal)).toBe(
    true,
  );
});

it("does not fall back to the deck after access is revoked", async () => {
  request
    .mockReset()
    .mockResolvedValueOnce(new Response(null, { status: 403 }));
  await expect(fileBrowser.browse({ projectId: "private" })).rejects.toThrow(
    "403",
  );
  expect(request).toHaveBeenCalledTimes(1);
  expect(request.mock.calls[0][0]).toBe(
    "/v1/app/file-projects/private/references",
  );
});
