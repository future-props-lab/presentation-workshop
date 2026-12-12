// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { beforeEach, afterEach, it, expect, vi } from "vitest";
import type { Context } from "@fpl/core-ui/assistant-model";
import { createPageBridge } from "@features/amadeus/PageContext";
import { workshopProjects } from "@fpl/core-ui/assistant-model";
import { createProjectSelection } from "@fpl/assistant-runtime/page";

const { selectedProjectContexts, useProjectSelection } =
  createProjectSelection(workshopProjects);

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
type Selection = ReturnType<typeof useProjectSelection>;
type Options = Parameters<typeof useProjectSelection>[0];
let root: Root;
let active: Selection;
function Consumer(props: Options) {
  active = useProjectSelection(props);
  return null;
}
const project = (id: string) => ({
  id,
  title: id,
  resource: "presentation" as const,
});
const context = (id: string, windowId = 1): Context => ({
  windowId,
  focused: true,
  projectResource: "presentation",
  projectId: id,
});
function render(input: Partial<Options> = {}) {
  act(() =>
    root.render(
      <Consumer
        owner="A"
        conversationId="c"
        pageContexts={[]}
        lastRunContexts={[]}
        standalone={false}
        {...input}
      />,
    ),
  );
  return active;
}
beforeEach(() => {
  root = createRoot(document.createElement("div"));
});
afterEach(() => {
  act(() => root.unmount());
  vi.restoreAllMocks();
  sessionStorage.clear();
});

it("rejects retained choices after owner or conversation changes, A to B to A, and unmount", () => {
  const old = render();
  act(() => old.setProjects([project("kept")]));
  expect(render({ owner: "B" }).projects).toEqual([]);
  act(() => old.setProjects([project("stale")]));
  expect(render().projects).toEqual([project("kept")]);
  const previous = active;
  expect(render({ conversationId: "d" }).projects).toEqual([]);
  render();
  act(() => previous.setProjects([project("reopened")]));
  expect(active.projects).toEqual([project("kept")]);
  const last = active;
  act(() => root.render(null));
  act(() => last.setProjects([]));
  expect(
    JSON.parse(sessionStorage.getItem("amadeus-projects:A:c")!).manual,
  ).toEqual([project("kept")]);
});

it("keeps exclusions across navigation, restores manual selection and discards redundant context", () => {
  const page = { ...context("deck"), unsaved: true };
  const input = { pageContexts: [page] };
  render(input);
  expect(active.projects).toEqual([project("deck")]);
  act(() => active.setProjects([project("manual")]));
  render({ conversationId: "d" });
  expect(render(input).projects).toEqual([project("manual")]);
  act(() => active.setProjects([project("manual"), project("deck")]));
  const contexts = selectedProjectContexts([page], active.projects, "A");
  expect(contexts).toMatchObject([
    { windowId: 0, projectId: "manual", accountId: "A", userId: "A" },
    {
      windowId: 1,
      projectId: "deck",
      unsaved: true,
      projectResource: "presentation",
    },
  ]);
  expect(render().projects.map((p) => p.id)).toEqual(["manual", "deck"]);
});

it("restores only explicit history in a pane but accepts page projects in a standalone window", () => {
  const lastRunContexts = [
    context("forced", 0),
    context("prior"),
    { ...context("foreign", 0), accountId: "other" },
  ];
  expect(render({ lastRunContexts }).projects).toEqual([project("forced")]);
  expect(render({ lastRunContexts, standalone: true }).projects).toEqual([
    project("forced"),
    project("prior"),
  ]);
});

it("rejects malformed saved records and limits both saved and visible choices to 20 distinct projects", () => {
  sessionStorage.setItem("amadeus-projects:A:c", "not-json");
  expect(render().projects).toEqual([]);
  const items = Array.from({ length: 24 }, (_, i) => project(String(i)));
  const values = [
    null,
    project(""),
    { resource: "invalid", id: "bad", title: "bad" },
    items[0],
    ...items,
  ];
  sessionStorage.setItem(
    "amadeus-projects:A:d",
    JSON.stringify({ manual: values, excluded: [null] }),
  );
  expect(render({ conversationId: "d" }).projects).toEqual(items.slice(0, 20));
  act(() => active.setProjects([items[0], ...items]));
  expect(
    JSON.parse(sessionStorage.getItem("amadeus-projects:A:d")!).manual,
  ).toEqual(items.slice(0, 20));
});
it("remains usable when storage is unavailable", () => {
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw Error("blocked");
  });
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw Error("blocked");
  });
  render();
  act(() => active.setProjects([project("local")]));
  expect(active.projects).toEqual([project("local")]);
});

it("keeps bridge ownership fixed and delivers picks and close exactly once", async () => {
  const close = vi.fn(),
    finished = vi.fn(),
    foreign = vi.fn();
  const a = createPageBridge("A", close);
  const b = createPageBridge("B", vi.fn());
  b.onAmadeusContexts(foreign);
  b.onAmadeusPickFinished(foreign);
  a.onAmadeusPickFinished(finished);
  await a.publishAmadeusContext({
    accountId: "B",
    userId: "C",
    windowId: 9,
    focused: false,
  });
  expect(await a.amadeusContexts()).toMatchObject([
    { accountId: "A", userId: "A", windowId: 1, focused: true },
  ]);
  await a.setAmadeusPickMode(true);
  await a.hideAmadeus();
  await a.finishAmadeusPick();
  expect(finished).toHaveBeenCalledTimes(1);
  expect(close).toHaveBeenCalledTimes(1);
  expect(foreign).not.toHaveBeenCalled();
});

it("old disposers cannot remove a re-registered source or locator, even with the same callback", async () => {
  const bridge = createPageBridge("A", vi.fn());
  const read = () => ({
    resource: "presentation" as const,
    projectId: "deck",
    application: "slides",
    selected: () => [{ kind: "slide" as const, id: "s", name: "Slide" }],
    resolve: () => undefined,
  });
  const oldSource = bridge.registerElementSource(read);
  const finish = vi.fn();
  bridge.onAmadeusPickFinished(finish);
  await bridge.setAmadeusPickMode(true);
  const removeSource = bridge.registerElementSource(read);
  await bridge.setAmadeusPickMode(true);
  oldSource();
  expect(finish).toHaveBeenCalledTimes(1);
  const [reference] = bridge.selectedAmadeusElements();
  expect(reference).toMatchObject({
    windowId: 1,
    target: { element_id: "s", project_id: "deck" },
  });
  const locate = async () => "found" as const;
  const oldLocator = bridge.onAmadeusLocate(locate);
  const removeLocator = bridge.onAmadeusLocate(locate);
  oldLocator();
  expect(await bridge.locateAmadeusReference(reference)).toBe("found");
  const pending = bridge.locateAmadeusReference(reference);
  removeLocator();
  expect(await pending).toBe("wrong-project");
  removeSource();
  expect(bridge.currentElementSource()).toBeUndefined();
  expect(finish).toHaveBeenCalledTimes(2);
});

it("keeps explicit resource identities distinct and drops foreign page data when resolving context", () => {
  const pageContexts = [
    context("same"),
    {
      ...context("same"),
      projectResource: undefined,
      path: "/w/thought-workshop/work",
    },
    {
      ...context("same"),
      title: "foreign",
      userId: "not-A",
      selection: { name: "n", value: "x" },
    },
  ];
  const { projects } = render({ pageContexts });
  expect(projects.map(({ resource }) => resource)).toEqual([
    "presentation",
    "thought",
  ]);
  const resolved = selectedProjectContexts(pageContexts, projects, "A");
  expect(resolved).toHaveLength(2);
  expect(
    resolved.every((item) => item.accountId === "A" && item.userId === "A"),
  ).toBe(true);
  expect(JSON.stringify(resolved)).not.toContain("foreign");
});

it("discards a pending location result when its source is replaced", async () => {
  const bridge = createPageBridge("A", vi.fn());
  const read = () => ({
    resource: "presentation" as const,
    projectId: "p",
    application: "slides",
    selected: () => [{ kind: "slide" as const, id: "slide", name: "Slide" }],
    resolve: () => undefined,
  });
  bridge.registerElementSource(read);
  const receipt = Promise.withResolvers<"found">();
  bridge.onAmadeusLocate(() => receipt.promise);
  const pending = bridge.locateAmadeusReference(
    bridge.selectedAmadeusElements()[0],
  );
  bridge.registerElementSource(read);
  receipt.resolve("found");
  expect(await pending).toBe("wrong-project");
});
