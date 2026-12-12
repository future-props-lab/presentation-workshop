// From web/: node_modules/.bin/playwright test -c e2e/playwright.config.ts
import { expect, test } from "@playwright/test";
import { fileURLToPath } from "node:url";
import { createServer, type ViteDevServer } from "vite";

let server: ViteDevServer;
test.beforeAll(async () => {
  server = await createServer({
    root: fileURLToPath(new URL("../", import.meta.url)),
    server: { host: "127.0.0.1", port: 0 },
    optimizeDeps: { entries: ["e2e/slide-gesture.html"] },
  });
  await server.listen();
});
test.afterAll(async () => {
  await server?.close();
});

test.beforeEach(async ({ page }) => {
  await page.goto(
    new URL("e2e/slide-gesture.html", server.resolvedUrls!.local[0]).href,
  );
  await expect(page.getByTestId("committed")).toHaveText("0,150,120");
  await page.locator(".presentation-canvas").evaluate((canvas) => {
    canvas.addEventListener("gotpointercapture", (event) => {
      const id = (event as PointerEvent).pointerId;
      if (canvas.hasPointerCapture(id))
        canvas.setAttribute("data-captured", String(id));
    });
    canvas.addEventListener("lostpointercapture", () =>
      canvas.removeAttribute("data-captured"),
    );
  });
});

test("native capture, the 4px threshold and final release coordinate", async ({
  page,
}) => {
  const canvas = page.locator(".presentation-canvas");
  const item = page.locator("[data-element-id=item]");
  const box = (await item.boundingBox())!;
  const x = Math.round(box.x + 30),
    y = Math.round(box.y + 30);
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + 4, y);
  await expect(canvas).toHaveAttribute("data-captured", /\d+/);
  await page.mouse.up();
  await expect(canvas).not.toHaveAttribute("data-captured", /\d+/);
  await expect(page.getByTestId("committed")).toHaveText("0,150,120");

  // CDP can release at a different point without inserting another mousemove.
  const session = await page.context().newCDPSession(page);
  await session.send("Input.dispatchMouseEvent", {
    type: "mousePressed",
    x,
    y,
    button: "left",
    buttons: 1,
    clickCount: 1,
  });
  await session.send("Input.dispatchMouseEvent", {
    type: "mouseMoved",
    x: x + 80,
    y: y + 40,
    button: "left",
    buttons: 1,
  });
  await expect(canvas).toHaveAttribute("data-captured", /\d+/);
  await expect(item).toHaveCSS("left", "230px");
  await expect(page.getByTestId("committed")).toHaveText("0,150,120");
  await session.send("Input.dispatchMouseEvent", {
    type: "mouseReleased",
    x: x + 104,
    y: y + 67,
    button: "left",
    buttons: 0,
    clickCount: 1,
  });
  await expect(canvas).not.toHaveAttribute("data-captured", /\d+/);
  await expect(page.getByTestId("committed")).toHaveText("1,254,187");
  await session.detach();
});

test("Escape cancels a captured drag and restores the selection after a marquee", async ({
  page,
}) => {
  const canvas = page.locator(".presentation-canvas");
  const item = page.locator("[data-element-id=item]");
  const rect = (await canvas.boundingBox())!;
  await item.hover();
  await page.mouse.down();
  await page.mouse.move(rect.x + rect.width + 15, rect.y + 200);
  await expect(canvas).toHaveAttribute("data-captured", /\d+/);
  await expect(item).not.toHaveCSS("left", "150px");
  await page.keyboard.press("Escape");
  await page.mouse.up();
  await expect(canvas).not.toHaveAttribute("data-captured", /\d+/);
  await expect(item).toHaveCSS("left", "150px");
  await expect(page.getByTestId("committed")).toHaveText("0,150,120");

  await page.getByRole("button", { name: "框选" }).click();
  await page.mouse.move(rect.x + 15, rect.y + 15);
  await page.mouse.down();
  await page.mouse.move(rect.x + 80, rect.y + 80);
  await expect(canvas).toHaveAttribute("data-captured", /\d+/);
  await expect(page.locator(".presentation-marquee")).toBeVisible();
  await expect(page.getByTestId("selection")).toHaveText("");
  await page.keyboard.press("Escape");
  await page.mouse.up();
  await expect(page.locator(".presentation-marquee")).toHaveCount(0);
  await expect(page.getByTestId("selection")).toHaveText("item");
  await expect(page.getByTestId("committed")).toHaveText("0,150,120");
});
