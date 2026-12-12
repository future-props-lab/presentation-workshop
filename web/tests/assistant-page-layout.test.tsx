// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { beforeEach, afterEach, it, expect, vi } from "vitest";
import { useAssistantSplitMinimum } from "@fpl/assistant-runtime/page-layout";
import { useAssistantElements } from "@fpl/assistant-runtime/elements";
import { amadeusTabKey } from "@fpl/assistant-runtime";
import type { AccountSessionContext } from "@features/accounts";
import {
  AmadeusPageProvider,
  AmadeusWorkspace,
} from "@features/amadeus/PageProvider";
import { useAmadeusBridge } from "@features/amadeus/PageContext";

vi.mock("@features/amadeus/Window", () => ({
  AmadeusWindow: ({
    standalone,
    splitLayout,
  }: {
    standalone?: boolean;
    splitLayout?: { toggle: () => void };
  }) => (
    <div data-standalone={!!standalone}>
      <textarea aria-label="向 Amadeus 提问" />
      {splitLayout && (
        <button id="toggle" onClick={splitLayout.toggle}>
          分屏
        </button>
      )}
    </div>
  ),
}));
vi.mock("@features/amadeus/SourceHost", () => ({
  AmadeusSourceHost: () => <div id="source-host" />,
}));
vi.mock("@shared/ui/LoadingState", () => ({ LoadingState: () => null }));

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
let root: Root;
let bridge: ReturnType<typeof useAmadeusBridge>;
let containerWidth: number;
const observers = new Set<() => void>();
const key = (owner: string) =>
  amadeusTabKey(owner, "pane", import.meta.env.VITE_FPL_SERVICE);
const pane = () => document.querySelector("aside");
const separator = () =>
  document.querySelector<HTMLElement>('[role="separator"]');
function Minimum({ width }: { width: number }) {
  useAssistantSplitMinimum(width);
  return null;
}
function Page({ minimum }: { minimum?: number }) {
  bridge = useAmadeusBridge();
  useAssistantElements({
    resource: "presentation",
    projectId: "test",
    application: "演示",
    selected: () => [],
    resolve: () => undefined,
  });
  return (
    <>
      <button id="trigger">触发</button>
      {minimum !== undefined && <Minimum width={minimum} />}
    </>
  );
}

async function render(owner: string, workspaceOnly = false, minimum?: number) {
  const session = { me: { user: { id: owner } } } as AccountSessionContext;
  await act(async () =>
    root.render(
      <AmadeusPageProvider session={session} workspaceOnly={workspaceOnly}>
        {workspaceOnly ? (
          <AmadeusWorkspace session={session} />
        ) : (
          <Page minimum={minimum} />
        )}
      </AmadeusPageProvider>,
    ),
  );
}

beforeEach(() => {
  sessionStorage.clear();
  vi.stubGlobal("innerWidth", 1400);
  containerWidth = 1400;
  vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockImplementation(
    () => containerWidth,
  );
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(private measure: () => void) {}
      observe() {
        observers.add(this.measure);
      }
      disconnect() {
        observers.delete(this.measure);
      }
    },
  );
  root = createRoot(document.body.appendChild(document.createElement("div")));
});
afterEach(() => {
  act(() => root.unmount());
  expect(observers.size).toBe(0);
  document.body.replaceChildren();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("never persists the previous account's open pane or size under another owner", async () => {
  sessionStorage.setItem(
    key("A"),
    JSON.stringify({ open: true, width: 456, split: true }),
  );
  sessionStorage.setItem(
    key("B"),
    JSON.stringify({ open: false, width: 520, split: false }),
  );
  await render("A");
  expect(separator()?.getAttribute("aria-valuenow")).toBe("456");
  const previous = bridge;
  await render("B");
  expect(pane()).toBeNull();
  expect(JSON.parse(sessionStorage.getItem(key("B"))!)).toEqual({
    open: false,
    width: 520,
    split: false,
  });
  await act(async () => {
    window.dispatchEvent(new Event("future-props:open-amadeus"));
  });
  await act(() => previous.hideAmadeus());
  expect(pane()).not.toBeNull();
  expect(separator()).toBeNull();
  await render("A");
  expect(separator()?.getAttribute("aria-valuenow")).toBe("456");
});

async function openPane() {
  document.getElementById("trigger")?.focus();
  await act(async () => {
    window.dispatchEvent(new Event("future-props:open-amadeus"));
  });
}
function escape(prevent = false) {
  const event = new KeyboardEvent("keydown", {
    key: "Escape",
    cancelable: true,
  });
  if (prevent) event.preventDefault();
  act(() => {
    window.dispatchEvent(event);
  });
}
function resize(viewport: number, container: number) {
  vi.stubGlobal("innerWidth", viewport);
  containerWidth = container;
  act(() => {
    window.dispatchEvent(new Event("resize"));
    observers.forEach((measure) => measure());
  });
}

it("keeps the page interactive during picking and restores focus in the correct order", async () => {
  resize(700, 700);
  sessionStorage.setItem(key("A"), "bad JSON");
  await render("A");
  expect(pane()).toBeNull();
  expect(bridge.currentElementSource()?.projectId).toBe("test");
  await openPane();
  const page = document.querySelector(".website-page")!;
  expect(page.hasAttribute("inert")).toBe(true);
  expect(document.activeElement).toBe(pane());
  await act(async () => {
    await bridge.setAmadeusPickMode(true);
  });
  expect(pane()?.hidden).toBe(true);
  expect(page.hasAttribute("inert")).toBe(false);
  escape();
  expect(pane()?.hidden).toBe(true);
  await act(() => bridge.finishAmadeusPick());
  expect(document.activeElement).toBe(pane()!.querySelector("textarea"));
  expect(page.hasAttribute("inert")).toBe(true);
  resize(701, 701);
  expect(page.hasAttribute("inert")).toBe(false);
  escape(true);
  expect(pane()).not.toBeNull();
  const modal = document.body.appendChild(document.createElement("div"));
  modal.setAttribute("role", "dialog");
  modal.dataset.state = "open";
  escape();
  expect(pane()).not.toBeNull();
  modal.remove();
  escape();
  expect(pane()).toBeNull();
  expect(document.activeElement).toBe(document.getElementById("trigger"));
});

it("uses actual workspace measurements, restores preferred width and clears a page minimum on unmount", async () => {
  await render("A");
  await openPane();
  expect(separator()?.getAttribute("aria-controls")).toBe(pane()!.id);
  expect(separator()?.getAttribute("aria-valuenow")).toBe("512");
  act(() => {
    separator()!.dispatchEvent(
      new KeyboardEvent("keydown", {
        bubbles: true,
        key: "ArrowLeft",
        shiftKey: true,
      }),
    );
  });
  expect(separator()?.getAttribute("aria-valuenow")).toBe("552");
  resize(1099, 1099);
  expect(separator()).toBeNull();
  resize(1100, 1012);
  expect(separator()).toBeNull();
  resize(1100, 1013);
  expect(separator()?.getAttribute("aria-valuenow")).toBe("401");
  resize(1400, 1400);
  await render("A", false, 1000);
  expect(separator()).toBeNull();
  await render("A", false, 900);
  expect(separator()?.getAttribute("aria-valuenow")).toBe("488");
  await render("A");
  expect(separator()?.getAttribute("aria-valuenow")).toBe("552");
  act(() => document.getElementById("toggle")!.click());
  expect(separator()).toBeNull();
  expect(JSON.parse(sessionStorage.getItem(key("A"))!)).toEqual({
    open: true,
    width: 552,
    split: false,
  });
});

it("keeps standalone mode separate from the saved pane without detaching the source host", async () => {
  await render("A", true);
  await openPane();
  expect(document.querySelector('[data-standalone="true"]')).not.toBeNull();
  expect(document.querySelector("#source-host")).not.toBeNull();
  expect(pane()).toBeNull();
  await render("A");
  expect(pane()).toBeNull();
  await openPane();
  await render("A", true);
  expect(pane()).toBeNull();
  expect(JSON.parse(sessionStorage.getItem(key("A"))!).open).toBe(true);
  await render("A");
  expect(pane()).not.toBeNull();
});
