// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, it, vi } from "vitest";
import { ProjectPicker } from "../src/features/amadeus/ProjectPicker";

const read = vi.hoisted(() => vi.fn());
vi.mock("@platform/api/client", () => ({ fetchApiJson: read }));
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

let dispose: () => Promise<void>;
afterEach(async () => {
  await dispose();
  read.mockReset();
});

async function mount() {
  const container = document.body.appendChild(document.createElement("div"));
  const root = createRoot(container);
  const client = new QueryClient();
  const onChange = vi.fn();
  dispose = async () => {
    await act(async () => root.unmount());
    client.clear();
    container.remove();
  };
  const render = async (owner: string) => {
    await act(async () =>
      root.render(
        <QueryClientProvider client={client}>
          <ProjectPicker
            owner={owner}
            selected={[]}
            onChange={onChange}
            disabled={false}
          />
        </QueryClientProvider>,
      ),
    );
  };
  await render("first");
  return { render, onChange };
}

async function click(label: string) {
  await act(async () =>
    document
      .querySelector<HTMLButtonElement>(`button[aria-label="${label}"]`)!
      .click(),
  );
}

async function waitForProject(title: string) {
  await act(async () => {
    await vi.waitFor(() => expect(document.body.textContent).toContain(title));
  });
}

it("keeps knowledge bases unpaged and follows the number of returned slides even on short pages", async () => {
  const pages: unknown[] = [];
  let thoughtArgs: unknown;
  read.mockImplementation(async (_path, init) => {
    const body = JSON.parse(init.body);
    if (body.operation === "thought.knowledge_bases") {
      thoughtArgs = body.arguments;
      return { result: [{ id: "same", title: "知识库" }] };
    }
    if (body.operation === "presentation.list_projects") {
      pages.push(body.arguments.query);
      const offset = body.arguments.query.offset;
      return {
        result: {
          total: 2,
          items: [{ id: offset ? "same" : "one", title: "演示" + offset }],
        },
      };
    }
    return { result: [] };
  });
  const { onChange } = await mount();
  expect(read).not.toHaveBeenCalled();
  await click("选择工坊项目");
  await waitForProject("演示1");
  expect(thoughtArgs).toEqual({});
  expect(pages).toEqual([
    { offset: 0, limit: 100 },
    { offset: 1, limit: 100 },
  ]);
  expect(document.body.textContent).toContain("知识库");
  await act(async () =>
    document
      .querySelector<HTMLElement>('[title="演示1"]')!
      .closest("label")!
      .click(),
  );
  expect(onChange).toHaveBeenCalledWith([
    { id: "same", resource: "presentation", title: "演示1" },
  ]);
});

it.each(["close", "switch"])(
  "cancels pending pages on %s and discards late responses without requesting a third page",
  async (action) => {
    let finish!: (response: unknown) => void;
    let pending!: AbortSignal;
    const offsets: number[] = [];
    read.mockImplementation(async (_path, init) => {
      const body = JSON.parse(init.body);
      if (body.operation !== "presentation.list_projects")
        return { result: [] };
      offsets.push(body.arguments.query.offset);
      if (offsets.length === 1)
        return {
          result: { total: 3, items: [{ id: "1", title: "旧第一页" }] },
        };
      if (offsets.length === 2) {
        pending = init.signal;
        return new Promise((resolve) => {
          finish = resolve;
        });
      }
      return { result: [{ id: "3", title: "当前演示" }] };
    });
    const { render } = await mount();
    await click("选择工坊项目");
    expect(pending.aborted).toBe(false);
    if (action === "close") {
      await click("关闭项目选择");
      await click("选择工坊项目");
    } else {
      await render("second");
    }
    expect(pending.aborted).toBe(true);
    await waitForProject("当前演示");
    await act(async () =>
      finish({ result: { total: 3, items: [{ id: "2", title: "旧第二页" }] } }),
    );
    expect(offsets).toEqual([0, 1, 0]);
    expect(document.body.textContent).toContain("当前演示");
    expect(document.body.textContent).not.toContain("旧");
  },
);
