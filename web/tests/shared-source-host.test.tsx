// @vitest-environment jsdom
import { NAVIGATION_COMMITTED } from "@fpl/navigation";
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, it, vi } from "vitest";
import {
  AmadeusPageContext,
  createPageBridge,
} from "../src/features/amadeus/PageContext";
import { AmadeusSourceHost } from "../src/features/amadeus/SourceHost";
import type { Reference } from "@fpl/core-ui/assistant-model";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const cleanups: Array<() => void> = [];
afterEach(() => {
  for (const cleanup of cleanups.splice(0)) cleanup();
  vi.unstubAllGlobals();
  document.body.replaceChildren();
});

function leaveAndReturn() {
  const previous = location.pathname;
  for (const path of ["/another-page", previous]) {
    history.replaceState({}, "", path);
    window.dispatchEvent(new Event(NAVIGATION_COMMITTED));
  }
}

async function mount() {
  const bridge = createPageBridge("account", vi.fn());
  const root = createRoot(
    document.body.appendChild(document.createElement("div")),
  );
  const unmount = () => act(() => root.unmount());
  cleanups.push(unmount);
  const render = (account: typeof bridge) =>
    act(async () =>
      root.render(
        <AmadeusPageContext value={account}>
          <div className="website-page">
            <input id="text" defaultValue="private-text" />
            <input
              id="password"
              type="password"
              defaultValue="private-password"
              data-amadeus-value="private-password"
            />
            <textarea id="notes" defaultValue="private-notes" />
            <input id="count" type="number" defaultValue="19" />
            <div data-amadeus-id="slide" id="slide" data-amadeus-name="预览">
              <button id="nested">编辑</button>
            </div>
          </div>
          <AmadeusSourceHost />
        </AmadeusPageContext>,
      ),
    );
  await render(bridge);
  const refs: Reference[] = [];
  cleanups.push(bridge.onAmadeusReference((ref) => refs.push(ref)));
  const pick = async (id: string) => {
    await bridge.setAmadeusPickMode(true);
    document.getElementById(id)!.click();
  };
  const editor = (refresh?: () => Promise<"updated" | "dirty">) =>
    bridge.registerElementSource(() => ({
      resource: "presentation",
      projectId: "p",
      application: "演示",
      refresh,
      selected: () => [],
      resolve: (id) => ({ id, name: "标题页", kind: "slide", unsaved: true }),
      locate: () => true,
    }));
  return {
    bridge,
    refs,
    pick,
    editor,
    render,
    unmount: () => {
      unmount();
      cleanups.splice(cleanups.indexOf(unmount), 1);
    },
  };
}

it("never captures private form contents and keeps numeric control values", async () => {
  const { pick, refs } = await mount();
  for (const id of ["text", "password", "notes", "count"]) await pick(id);
  expect(refs.map((ref) => ref.value)).toEqual(["", "", "", "19"]);
  expect(JSON.stringify(refs)).not.toContain("private-");
});

it("uses the editor adapter, ignores nested actions and stops on Escape or navigation", async () => {
  const { pick, refs, editor, bridge } = await mount();
  editor();
  await pick("nested");
  expect(refs).toHaveLength(0);
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
  document.getElementById("slide")!.click();
  expect(refs).toHaveLength(0);
  await pick("slide");
  expect(refs[0]).toMatchObject({
    name: "标题页",
    target: { project_id: "p", element_id: "slide", unsaved: true },
  });
  await bridge.setAmadeusPickMode(true);
  window.dispatchEvent(new Event(NAVIGATION_COMMITTED));
  document.getElementById("slide")!.click();
  expect(refs).toHaveLength(1);
  expect(
    document.querySelector<HTMLElement>(".amadeus-picker-tip")!.hidden,
  ).toBe(true);
});

it("drops a pending locate after navigation even when the project and path are reused", async () => {
  const { editor, bridge, pick, refs } = await mount();
  editor();
  await pick("slide");
  const frames: FrameRequestCallback[] = [];
  vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) =>
    frames.push(callback),
  );
  const pending = bridge.locateAmadeusReference(refs[0]);
  leaveAndReturn();
  while (frames.length) frames.shift()!(0);
  expect(await pending).toBe("wrong-project");
  expect(document.querySelector(".amadeus-located")).toBeNull();
});

it("ignores stale refreshes and detaches bridge and DOM listeners on unmount", async () => {
  const { editor, bridge, unmount } = await mount();
  const change = { resource: "presentation", projectId: "p" };
  const resolves: Array<(result: "dirty" | "updated") => void> = [];
  const refresh = vi.fn(
    () => new Promise<"dirty" | "updated">((resolve) => resolves.push(resolve)),
  );
  cleanups.push(editor(refresh));
  await bridge.publishAmadeusMutation({ ...change, projectId: "other" });
  expect(refresh).not.toHaveBeenCalled();
  await bridge.publishAmadeusMutation(change);
  leaveAndReturn();
  resolves[0]("dirty");
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(document.querySelector(".amadeus-mutation-banner")).toBeNull();
  await bridge.publishAmadeusMutation(change);
  resolves[1]("dirty");
  await vi.waitFor(() =>
    expect(
      document.querySelector(".amadeus-mutation-banner")?.textContent,
    ).toContain("未保存"),
  );
  await bridge.publishAmadeusMutation(change);
  await bridge.setAmadeusPickMode(true);
  const publish = vi.spyOn(bridge, "publishAmadeusContext");
  unmount();
  resolves[2]("dirty");
  await bridge.publishAmadeusMutation(change);
  window.dispatchEvent(new Event(NAVIGATION_COMMITTED));
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(publish).not.toHaveBeenCalled();
  expect(refresh).toHaveBeenCalledTimes(3);
  expect(
    document.querySelector(
      ".amadeus-picker-tip,.amadeus-picker-label,.amadeus-picker-outline,.amadeus-mutation-banner",
    ),
  ).toBeNull();
});

it("clears account-specific selection and rejects late callbacks when the bridge changes", async () => {
  const { bridge, editor, render, pick, refs } = await mount();
  const change = { resource: "presentation", projectId: "p" };
  let resolveRefresh!: (value: "dirty") => void;
  cleanups.push(
    editor(
      () =>
        new Promise((resolve) => {
          resolveRefresh = resolve;
        }),
    ),
  );
  await pick("slide");
  const frames: FrameRequestCallback[] = [];
  vi.stubGlobal("requestAnimationFrame", (callback: FrameRequestCallback) =>
    frames.push(callback),
  );
  window.dispatchEvent(
    new CustomEvent("future-props:amadeus-context", {
      detail: {
        projectId: "p",
        selection: { id: "slide", name: "previous", value: "previous" },
      },
    }),
  );
  const switched = bridge.locateAmadeusReference(refs[0]);
  await bridge.publishAmadeusMutation(change);
  const next = createPageBridge("next-account", vi.fn());
  await render(next);
  resolveRefresh("dirty");
  while (frames.length) frames.shift()!(0);
  expect(await switched).toBe("wrong-project");
  await bridge.setAmadeusPickMode(true);
  expect(
    document.querySelector<HTMLElement>(".amadeus-picker-tip")!.hidden,
  ).toBe(true);
  window.dispatchEvent(
    new CustomEvent("future-props:amadeus-context", {
      detail: { title: "next" },
    }),
  );
  const [context] = await next.amadeusContexts();
  expect(context.accountId).toBe("next-account");
  expect(context.selection).toBeUndefined();
  expect(context.projectId).toBeUndefined();
  expect(
    document.querySelector(".amadeus-located,.amadeus-mutation-banner"),
  ).toBeNull();
});

it("scopes refreshes to the registered editor even if another owner or mount has the same project ID", async () => {
  const first = await mount();
  const second = await mount();
  const result = Promise.withResolvers<"dirty" | "updated">();
  const refresh = vi.fn(() => result.promise);
  const other = vi.fn(async () => "updated" as const);
  cleanups.push(first.editor(refresh), second.editor(other));
  const change = { resource: "presentation", projectId: "p" };
  await second.bridge.publishAmadeusMutation(change);
  expect(other).toHaveBeenCalledTimes(1);
  expect(refresh).not.toHaveBeenCalled();
  await first.bridge.publishAmadeusMutation(change);
  expect(refresh).toHaveBeenCalledTimes(1);
  cleanups.push(first.editor(other));
  result.resolve("dirty");
  await result.promise;
  expect(document.querySelector(".amadeus-mutation-banner")).toBeNull();
  expect(other).toHaveBeenCalledTimes(1);
});
