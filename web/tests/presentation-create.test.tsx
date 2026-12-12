// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AccountAccessProvider } from "@platform/auth/AccountAccess";
import { ApiError } from "@fpl/http-errors";
import { PresentationLibrary } from "@features/presentation-workshop/PresentationLibrary";
import { TemplateLibrary } from "@features/presentation-workshop/master/TemplateLibrary";
import { studioDefinition } from "@features/presentation-workshop/master/studioPreview";
import { EditorFeedback } from "@features/presentation-workshop/editor/EditorFeedback";
import { presentationKeys } from "@features/presentation-workshop/queryKeys";
import { usePresentationDraft } from "@features/presentation-workshop/usePresentationDraft";
import { newDeck } from "@features/presentation-workshop/templates";
import type { Project } from "@features/presentation-workshop/types";

const api = vi.hoisted(() => ({ GET: vi.fn(), POST: vi.fn(), PUT: vi.fn() }));
vi.mock("@platform/api/client", async () => ({
  api,
  ApiError: (await import("@fpl/http-errors")).ApiError,
  unwrap: (value: unknown) => value,
}));
vi.mock("@features/presentation-workshop/SlideSurface", () => ({
  SlidePreview: () => null,
}));
vi.mock("@features/presentation-workshop/exchange/ImportButton", () => ({
  ImportButton: () => null,
}));
vi.mock("@shared/ui/WorkshopAppChrome", () => ({
  WorkshopAppChrome: ({ actions }: { actions: React.ReactNode }) => (
    <>{actions}</>
  ),
  WorkshopSearch: ({ onChange }: { onChange: (value: string) => void }) => (
    <button onClick={() => onChange("原稿")}>筛选文稿</button>
  ),
}));
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
const opened = vi.fn(),
  details = vi.fn();
let root: Root, host: HTMLDivElement, client: QueryClient, source: Project;
let draft: ReturnType<typeof usePresentationDraft>;
function Conflict({ readOnly }: { readOnly: boolean }) {
  draft = usePresentationDraft(source, vi.fn());
  return (
    <EditorFeedback
      error=""
      draft={draft}
      projectId={source.id}
      readOnly={readOnly}
      onOpen={opened}
      report={vi.fn()}
      setTitleDraft={vi.fn()}
      select={vi.fn()}
      setEditing={vi.fn()}
    />
  );
}
beforeEach(() => {
  vi.resetAllMocks();
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  source = {
    id: "source",
    title: "原稿",
    revision: 7,
    document: newDeck(),
  } as Project;
  client.setQueryData(presentationKeys.project(source.id), source);
  api.GET.mockImplementation((url: string, options) => {
    if (url.endsWith("/{project_id}"))
      return details(options.params.path.project_id);
    return { items: [{ ...source, definition: studioDefinition() }], total: 1 };
  });
});
afterEach(() => {
  act(() => root.unmount());
  client.clear();
  host.remove();
});
async function mount(page = "library", owner = "A", readOnly = false) {
  await act(async () =>
    root.render(
      <QueryClientProvider client={client}>
        <AccountAccessProvider
          permissions={readOnly ? [] : ["content.write"]}
          userId={owner}
        >
          {page === "library" ? (
            <PresentationLibrary onOpen={opened} readOnly={readOnly} />
          ) : page === "templates" ? (
            <TemplateLibrary
              onOpen={opened}
              onEdit={vi.fn()}
              readOnly={readOnly}
            />
          ) : (
            <Conflict readOnly={readOnly} />
          )}
        </AccountAccessProvider>
      </QueryClientProvider>,
    ),
  );
  await act(async () => {
    await new Promise((resolve) => setTimeout(resolve, 20));
  });
}
function button(label: string) {
  const result = [...document.querySelectorAll("button")].find(
    (b) =>
      b.getAttribute("aria-label") === label || b.textContent?.trim() === label,
  );
  if (!result)
    throw new Error("missing " + label + " in " + document.body.textContent);
  return result;
}
async function click(label: string, double = false) {
  const b = button(label);
  await act(async () => {
    b.click();
    if (double) b.click();
  });
}
async function submit(label: string) {
  await click(label);
  await act(async () => {
    const form = document.querySelector("form")!;
    for (let n = 0; n < 2; n++)
      form.dispatchEvent(
        new Event("submit", { bubbles: true, cancelable: true }),
      );
  });
}
function uncertain() {
  api.POST.mockRejectedValueOnce(new Error("timeout")).mockResolvedValue({
    id: "copy",
  });
  details.mockResolvedValue({ ...source, id: "copy" });
}
function expectSameRequest() {
  expect(api.POST).toHaveBeenCalledTimes(2);
  const [first, retry] = api.POST.mock.calls;
  expect(first[1].headers["X-FPL-Operation-ID"]).toBeTruthy();
  expect(retry).toEqual(first);
}
it("captures generated slide ids and retries only GET after a receipt", async () => {
  uncertain();
  details.mockRejectedValueOnce(new Error("offline"));
  await mount();
  await submit("新建演示文稿");
  expect(api.POST).toHaveBeenCalledTimes(1);
  expect(api.POST.mock.calls[0][1].body.document.slides[0].id).toBeTruthy();
  await click("筛选文稿");
  await click("重试上次创建", true);
  expect(opened).not.toHaveBeenCalled();
  await click("重新读取项目", true);
  expectSameRequest();
  expect(details.mock.calls).toEqual([["copy"], ["copy"]]);
  expect(opened).toHaveBeenCalledExactlyOnceWith("copy");
});
it("copies the original selection once and never re-reads its source on retry", async () => {
  uncertain();
  details.mockResolvedValueOnce(source);
  await mount();
  await click("文稿操作 原稿");
  await click("复制 原稿", true);
  const id = source.document.slides[0].id;
  source.document.slides[0].id = "changed";
  await click("重试上次创建");
  expectSameRequest();
  expect(api.POST.mock.calls[1][1].body.document.slides[0].id).toBe(id);
  expect(details.mock.calls).toEqual([["source"], ["copy"]]);
  expect(opened).toHaveBeenCalledExactlyOnceWith("copy");
});
it.each(["owner", "write", "cache", "unmount"])(
  "retires a late source GET on %s change",
  async (mode) => {
    let resolve!: (p: Project) => void;
    details.mockReturnValue(
      new Promise((r) => {
        resolve = r;
      }),
    );
    await mount();
    await click("文稿操作 原稿");
    await click("复制 原稿");
    expect(details).toHaveBeenCalledOnce();
    if (mode === "unmount") act(() => root.render(null));
    else if (mode === "cache") act(() => client.clear());
    else {
      await mount("library", mode === "owner" ? "B" : "A", mode === "write");
      await mount();
    }
    await act(async () => resolve(source));
    expect(api.POST).not.toHaveBeenCalled();
  },
);
it.each([
  ["使用模板", "templates"],
  ["基于示例新建", "examples"],
])("freezes the selected revision for %s", async (label, kind) => {
  uncertain();
  await mount("templates");
  await submit(label);
  source.revision++;
  await click("重试上次创建");
  expectSameRequest();
  const [url, options] = api.POST.mock.calls[0];
  expect(url).toContain("/" + kind + "/");
  expect(options.body).toEqual({ expected_revision: 7, title: "原稿" });
  expect(opened).toHaveBeenCalledExactlyOnceWith("copy");
});
it("ignores a creation receipt after a write permission cycle", async () => {
  let resolve!: (p: Project) => void;
  api.POST.mockReturnValue(
    new Promise((r) => {
      resolve = r;
    }),
  );
  await mount();
  await submit("新建演示文稿");
  await mount("library", "A", true);
  await mount();
  await act(async () => resolve(source));
  expect(opened).not.toHaveBeenCalled();
  expect(button("新建演示文稿").disabled).toBe(false);
});
it("leaves subsequent edits intact when a conflict copy is recovered", async () => {
  uncertain();
  api.PUT.mockRejectedValue(new ApiError("冲突", { current: source }, 409));
  await mount("editor");
  await act(async () => {
    draft.commit((d) => ({ ...d, title: "本地" }));
    await draft.flush().catch(() => {});
  });
  await click("另存为副本", true);
  act(() => draft.commit((d) => ({ ...d, title: "后续修改" })));
  await click("重试上次创建");
  expectSameRequest();
  expect(api.POST.mock.calls[1][1].body.title).toBe("本地（副本）");
  expect(draft.current().title).toBe("后续修改");
  expect(draft.isDirty()).toBe(true);
  expect(opened).not.toHaveBeenCalled();
  expect(host.textContent).toContain("副本已创建");
});
it("resets the pending document dialog when access is revoked", async () => {
  await mount();
  await click("新建演示文稿");
  expect(document.querySelector("form")).not.toBeNull();
  await mount("library", "A", true);
  await mount();
  expect(document.querySelector("form")).toBeNull();
  expect(api.POST).not.toHaveBeenCalled();
});
it("abandons the old operation before generating a distinct blank deck", async () => {
  uncertain();
  await mount();
  await submit("新建演示文稿");
  await click("放弃重试");
  await submit("新建演示文稿");
  const [a, b] = api.POST.mock.calls.map(([, options]) => options);
  expect(a.headers).not.toEqual(b.headers);
  expect(a.body.document.slides[0].id).not.toBe(b.body.document.slides[0].id);
  expect(opened).toHaveBeenCalledExactlyOnceWith("copy");
});
it("never opens a deleted replay target or resends the POST after a 404", async () => {
  uncertain();
  details.mockRejectedValueOnce(new ApiError("deleted", {}, 404));
  await mount();
  await submit("新建演示文稿");
  await click("重试上次创建");
  expectSameRequest();
  expect(host.textContent).toContain("项目已删除");
  expect(host.textContent).not.toContain("重新读取项目");
  expect(opened).not.toHaveBeenCalled();
});
it("adopts a conflict copy if the local draft has not changed", async () => {
  uncertain();
  api.PUT.mockRejectedValue(new ApiError("冲突", { current: source }, 409));
  await mount("editor");
  await act(async () => {
    draft.commit((d) => ({ ...d, title: "本地" }));
    await draft.flush().catch(() => {});
  });
  await click("另存为副本", true);
  expect(button("加载服务器版本").disabled).toBe(true);
  await click("重试上次创建");
  expectSameRequest();
  expect(draft.isDirty()).toBe(false);
  expect(opened).toHaveBeenCalledExactlyOnceWith("copy");
});
