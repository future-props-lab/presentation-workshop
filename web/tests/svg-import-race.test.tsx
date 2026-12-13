// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { beforeEach, afterEach, expect, it, vi } from "vitest";
import { SvgImport } from "../src/features/presentation-workshop/SvgImport";
vi.mock("@shared/ui/ResponsiveImage", () => ({ ResponsiveImage: (props: object) => <img {...props} /> }));
const network = vi.hoisted(() => ({ preview: vi.fn() }));
vi.mock("../src/features/presentation-workshop/api", () => ({ previewSvg: network.preview }));
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
function deferred() { let resolve!: (value: string) => void, reject!: (reason: unknown) => void; const promise = new Promise<string>((a, b) => { resolve = a; reject = b; }); return { promise, resolve, reject }; }
function file(name: string, pending: ReturnType<typeof deferred>) { const value = new File(["svg"], name, { type: "image/svg+xml" }); Object.defineProperty(value, "text", { value: () => pending.promise }); return value; }
let root: Root, host: HTMLDivElement;
beforeEach(() => { network.preview.mockReset().mockImplementation(() => new Promise(() => {})); host = document.body.appendChild(document.createElement("div")); root = createRoot(host); });
afterEach(() => { act(() => root.unmount()); host.remove(); });
async function mount(initialFile?: File) { await act(async () => root.render(<SvgImport initialFile={initialFile} onConfirm={async () => {}} busy={false} />)); }
function choose(value: File) { const input = host.querySelector('input[type="file"]')!; Object.defineProperty(input, "files", { configurable: true, value: [value] }); input.dispatchEvent(new Event("change", { bubbles: true })); }
async function settle(action: () => void) { await act(async () => { action(); await Promise.resolve(); await Promise.resolve(); }); }
it("a late initial file must not overwrite a manually selected newer SVG", async () => {
  const initial = deferred(), current = deferred(); await mount(file("initial.svg", initial));
  await settle(() => choose(file("current.svg", current))); await settle(() => current.resolve('<svg id="current"/>'));
  expect(host.querySelector("textarea")!.value).toContain('id="current"');
  await settle(() => initial.resolve('<svg id="initial"/>'));
  expect(host.querySelector("textarea")!.value).toContain('id="current"');
});
it("a previous manual read failure must not replace a new file's clean error state", async () => {
  const old = deferred(), current = deferred(); await mount();
  await settle(() => choose(file("old.svg", old))); await settle(() => choose(file("current.svg", current)));
  await settle(() => current.resolve('<svg id="current"/>')); await settle(() => old.reject(new Error("stale read")));
  expect(host.textContent).not.toContain("读取 SVG 文件失败"); expect(host.querySelector("textarea")!.value).toContain('id="current"');
});
it("the active file still reports its own read failure", async () => {
  const current = deferred(); await mount(); await settle(() => choose(file("current.svg", current)));
  await settle(() => current.reject(new Error("current read"))); expect(host.textContent).toContain("读取 SVG 文件失败");
});


function editSource(text: string) {
  const textarea = host.querySelector("textarea")!;
  Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")!.set!.call(textarea, text);
  textarea.dispatchEvent(new Event("input", { bubbles: true }));
}
it("a late initial file must not overwrite manually edited SVG code", async () => {
  const initial = deferred(); await mount(file("initial.svg", initial));
  await settle(() => editSource('<svg id="manual"/>'));
  expect(host.querySelector("textarea")!.value).toContain('id="manual"');
  await settle(() => initial.resolve('<svg id="initial"/>'));
  expect(host.querySelector("textarea")!.value).toContain('id="manual"');
});
it("a late initial-file failure cannot overwrite a newer selected file's clean state", async () => {
  const initial = deferred(), current = deferred(); await mount(file("initial.svg", initial));
  await settle(() => choose(file("current.svg", current))); await settle(() => current.resolve('<svg id="current"/>'));
  await settle(() => initial.reject(new Error("obsolete initial")));
  expect(host.textContent).not.toContain("读取 SVG 文件失败");
});
it("a new initialFile prop keeps ownership against its predecessor", async () => {
  const old = deferred(), current = deferred(); await mount(file("old.svg", old));
  await mount(file("current.svg", current)); await settle(() => current.resolve('<svg id="current"/>'));
  await settle(() => old.resolve('<svg id="old"/>'));
  expect(host.querySelector("textarea")!.value).toContain('id="current"');
});
it("choosing a new file retains the existing preview AbortSignal boundary", async () => {
  const initial = deferred(), current = deferred(); await mount(file("initial.svg", initial));
  await settle(() => initial.resolve('<svg id="initial"/>'));
  const check = [...host.querySelectorAll("button")].find(b => b.textContent?.includes("检查并预览"))!;
  await settle(() => check.click());
  expect(network.preview).toHaveBeenCalledOnce(); const signal = network.preview.mock.calls[0][1] as AbortSignal;
  expect(signal.aborted).toBe(false); await settle(() => choose(file("current.svg", current)));
  expect(signal.aborted).toBe(true);
});
it("oversize selection stays rejected even if an earlier initial read resolves", async () => {
  const initial = deferred(); await mount(file("initial.svg", initial));
  const tooLarge = new File([new Uint8Array(2 * 1024 * 1024 + 1)], "large.svg", { type: "image/svg+xml" });
  const read = vi.fn(); Object.defineProperty(tooLarge, "text", { value: read });
  await settle(() => choose(tooLarge)); expect(read).not.toHaveBeenCalled();
  expect(host.textContent).toContain("SVG 不能超过 2 MiB");
  await settle(() => initial.resolve('<svg id="old"/>'));
  expect(host.querySelector("textarea")!.value).toBe("");
});
