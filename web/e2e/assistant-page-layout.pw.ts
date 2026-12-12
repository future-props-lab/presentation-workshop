// From web/: node_modules/.bin/playwright test -c e2e/playwright.config.ts assistant-page-layout
import { expect, test } from "@playwright/test";
import { fileURLToPath } from "node:url";
import { createServer, type ViteDevServer } from "vite";

let server: ViteDevServer;
test.beforeAll(async () => {
  server = await createServer({
    root: fileURLToPath(new URL("../", import.meta.url)),
    server: { host: "127.0.0.1", port: 0 },
    optimizeDeps: { entries: ["e2e/assistant-page-layout.html"] },
  });
  await server.listen();
});
test.afterAll(async () => {
  await server?.close();
});

test("captured split drag can be cancelled without dismissing the pane", async ({
  page,
}) => {
  await page.goto(
    new URL("e2e/assistant-page-layout.html", server.resolvedUrls!.local[0])
      .href,
  );
  const trigger = page.getByText("测试打开事件");
  await trigger.click();
  const handle = page.getByRole("separator");
  const panel = page.getByRole("complementary");
  await expect(panel).toBeFocused();
  await expect(handle).toHaveAttribute("aria-valuenow", "527");
  const box = (await handle.boundingBox())!;
  const x = box.x + box.width / 2;
  const y = box.y + box.height / 2;
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x - 70, y);
  await expect(handle).toHaveAttribute("aria-valuenow", "597");
  await page.keyboard.press("Escape");
  await page.mouse.up();
  await expect(handle).toHaveAttribute("aria-valuenow", "527");
  await page.mouse.move(x, y);
  await page.mouse.down();
  await page.mouse.move(x + 50, y);
  await page.mouse.up();
  await expect(handle).toHaveAttribute("aria-valuenow", "477");
  await page.reload();
  await expect(handle).toHaveAttribute("aria-valuenow", "477");
  await handle.dblclick();
  await expect(handle).toHaveAttribute("aria-valuenow", "527");
  await page.keyboard.press("Escape");
  await expect(panel).toHaveCount(0);

  await page.setViewportSize({ width: 390, height: 844 });
  await trigger.click();
  const editor = page.locator(".website-page");
  await expect(editor).toHaveAttribute("inert", "");
  await expect(handle).toHaveCount(0);
  await page.getByRole("button", { name: "选取", exact: true }).click();
  await expect(editor).not.toHaveAttribute("inert", "");
  await page.getByText("选取结束").click();
  await expect(page.getByRole("textbox")).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(trigger).toBeFocused();
});
