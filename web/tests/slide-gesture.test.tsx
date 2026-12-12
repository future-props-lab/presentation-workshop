// @vitest-environment jsdom
import { act, useRef, type ComponentProps } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { SlideCanvas } from "../src/features/presentation-workshop/SlideCanvas";
import {
  newElement,
  newSlide,
  newDeck,
} from "../src/features/presentation-workshop/templates";
import { groupSelection } from "../src/features/presentation-workshop/scene/model";
import { newConnection } from "../src/features/presentation-workshop/scene/connectionEditing";
import { usePresentationDraft } from "../src/features/presentation-workshop/usePresentationDraft";
import { usePresentationHistory } from "../src/features/presentation-workshop/usePresentationHistory";
import { useTemplateHistory } from "../src/features/presentation-workshop/master/canvas/useTemplateHistory";
import {
  canvasScene,
  commitCanvas,
} from "../src/features/presentation-workshop/master/canvas/canvasModel";
import { studioDefinition } from "../src/features/presentation-workshop/master/studioPreview";
import { editableDefinition } from "../src/features/presentation-workshop/master/nativeScenes";
import type {
  Slide,
  Project,
} from "../src/features/presentation-workshop/types";

vi.mock("../src/features/presentation-workshop/api", () => ({
  saveProject: vi.fn(),
  createProject: vi.fn(),
}));
vi.mock("@platform/sync/resourceBroadcast", () => ({
  publishResourceRevision: vi.fn(),
}));
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
type Props = ComponentProps<typeof SlideCanvas>;
let host: HTMLDivElement, root: Root, props: Props;
const replace = vi.fn(),
  select = vi.fn(),
  transient = vi.fn();
const element = newElement("rect", {
  id: "item",
  x: 150,
  y: 120,
  width: 100,
  height: 80,
});
const slide: Slide = { ...newSlide(), elements: [element] };
const canvas = () => host.querySelector<HTMLElement>(".presentation-canvas")!;
const item = () => canvas().querySelector("[data-element-id]")!;
const captured = new Map<number, HTMLElement>();
beforeEach(() => {
  vi.clearAllMocks();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  // jsdom doesn't provide native capture. Dispatch pointer events on the canvas as the browser would.
  Object.assign(HTMLElement.prototype, {
    setPointerCapture(this: HTMLElement, id: number) {
      captured.set(id, this);
    },
    hasPointerCapture(this: HTMLElement, id: number) {
      return captured.get(id) === this;
    },
    releasePointerCapture(id: number) {
      captured.delete(id);
    },
  });
  host = document.createElement("div");
  document.body.append(host);
  root = createRoot(host);
  props = {
    slide,
    selected: [element.id],
    select,
    replace,
    editing: null,
    setEditing: vi.fn(),
    onText: vi.fn(),
    onComposition: vi.fn(),
    onReady: vi.fn(),
    zoom: 1,
    readOnly: false,
    historyGesture: { current: null },
    onTransient: transient,
  };
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  captured.clear();
  for (const name of [
    "setPointerCapture",
    "hasPointerCapture",
    "releasePointerCapture",
  ])
    Reflect.deleteProperty(HTMLElement.prototype, name);
  vi.unstubAllGlobals();
});
function render(patch: Partial<Props> = {}) {
  props = { ...props, ...patch };
  act(() => root.render(<SlideCanvas {...props} />));
}
function pointer(
  target: Element,
  type: string,
  x: number,
  y: number,
  id = 1,
  altKey = true,
) {
  const event = new MouseEvent(type, {
    bubbles: true,
    cancelable: true,
    clientX: x,
    clientY: y,
    altKey,
  });
  Object.defineProperty(event, "pointerId", { value: id });
  act(() => {
    target.dispatchEvent(event);
  });
}
function begin() {
  pointer(item(), "pointerdown", 160, 130);
  pointer(canvas(), "pointermove", 180, 140);
}
function key(target: Element, key: string) {
  act(() => {
    target.dispatchEvent(
      new KeyboardEvent("keydown", {
        key,
        ctrlKey: key === "z",
        bubbles: true,
        cancelable: true,
      }),
    );
  });
}
it("previews without committing, applies the last pointerup position exactly once", () => {
  render();
  begin();
  expect(transient.mock.calls.at(-1)?.[0].elements[0]).toMatchObject({
    x: 170,
    y: 130,
  });
  expect(replace).not.toHaveBeenCalled();
  pointer(canvas(), "pointerup", 191, 155);
  pointer(canvas(), "pointerup", 200, 160);
  expect(replace).toHaveBeenCalledTimes(1);
  expect(replace.mock.calls[0][0].elements[0]).toMatchObject({
    x: 181,
    y: 145,
  });
  expect(transient).toHaveBeenLastCalledWith(null);
  expect(captured.size).toBe(0);
});
it("requires more than four screen pixels even at a different zoom", () => {
  render({ zoom: 0.5 });
  for (const dx of [0, 4, 5]) {
    pointer(item(), "pointerdown", 80, 65);
    pointer(canvas(), "pointerup", 80 + dx, 65);
  }
  expect(replace).toHaveBeenCalledTimes(1);
  expect(replace.mock.calls[0][0].elements[0].x).toBe(160);
});
it.each([
  "pointercancel",
  "lostpointercapture",
  "Escape",
  "blur",
  "undo",
  "slide",
  "readOnly",
])("cancels on %s without committing a preview", (reason) => {
  render();
  begin();
  if (reason === "blur")
    act(() => {
      window.dispatchEvent(new Event("blur"));
    });
  else if (reason === "Escape") key(canvas(), reason);
  else if (reason === "undo")
    act(() => {
      expect(props.historyGesture!.current!()).toBe(true);
    });
  else if (reason === "slide") render({ slide: { ...slide, id: "other" } });
  else if (reason === "readOnly") render({ readOnly: true });
  else pointer(canvas(), reason, 180, 140);
  pointer(canvas(), "pointerup", 195, 155);
  expect(replace).not.toHaveBeenCalled();
  expect(transient).toHaveBeenLastCalledWith(null);
  expect(captured.size).toBe(0);
  act(() => {
    expect(props.historyGesture!.current!()).toBe(false);
  });
});
it.each(["pointercancel", "lostpointercapture"])(
  "ignores %s from an unrelated pointer",
  (reason) => {
    render();
    begin();
    pointer(canvas(), reason, 210, 141, 2);
    pointer(canvas(), "pointerup", 200, 160);
    expect(replace).toHaveBeenCalledTimes(1);
  },
);
it("restores the original selection on marquee cancellation", () => {
  const done = vi.fn();
  render({ boxSelect: true, onBoxSelectEnd: done });
  pointer(canvas(), "pointerdown", 10, 10);
  pointer(canvas(), "pointermove", 30, 40);
  expect(select).toHaveBeenLastCalledWith([]);
  key(canvas(), "Escape");
  expect(select).toHaveBeenLastCalledWith(["item"]);
  expect(done).toHaveBeenCalledTimes(1);
  expect(replace).not.toHaveBeenCalled();
});
it("keeps text editor presses out of canvas selection", () => {
  render({ referenceOverlay: <div className="presentation-text-editor" /> });
  pointer(
    canvas().querySelector(".presentation-text-editor")!,
    "pointerdown",
    1,
    1,
  );
  pointer(canvas(), "pointerup", 20, 30);
  expect(select).not.toHaveBeenCalled();
  expect(props.setEditing).not.toHaveBeenCalled();
});
it.each([".presentation-connection-hit", "[data-connection-label]"])(
  "routes %s before the element gesture",
  (selector) => {
    const edge = { ...newConnection(newSlide(), []), label: "edge" };
    render({
      slide: { ...slide, connections: [edge] },
      onSelectConnection: vi.fn(),
    });
    pointer(canvas().querySelector(selector)!, "pointerdown", 450, 300);
    pointer(canvas(), "pointermove", 480, 321);
    pointer(canvas(), "pointerup", 490, 330);
    expect(select).not.toHaveBeenCalled();
    expect(replace).toHaveBeenCalledTimes(1);
    expect(replace.mock.calls[0][0].elements).toEqual(slide.elements);
    expect(replace.mock.calls[0][0].connections).not.toEqual([edge]);
  },
);

it.each([".presentation-connection-hit", "[data-connection-label]"])(
  "keeps %s active across unrelated capture events",
  (selector) => {
    const edge = { ...newConnection(newSlide(), []), label: "edge" };
    render({
      slide: { ...slide, connections: [edge] },
      onSelectConnection: vi.fn(),
    });
    pointer(canvas().querySelector(selector)!, "pointerdown", 450, 300);
    pointer(canvas(), "pointermove", 480, 321);
    pointer(canvas(), "lostpointercapture", 500, 300, 2);
    pointer(canvas(), "pointercancel", 500, 300, 2);
    pointer(canvas(), "pointerup", 490, 330);
    expect(replace).toHaveBeenCalledTimes(1);
  },
);
it("does not let a second pointer take ownership of the first drag", () => {
  render();
  begin();
  pointer(item(), "pointerdown", 450, 300, 2);
  pointer(canvas(), "pointerup", 480, 310, 2);
  expect(replace).not.toHaveBeenCalled();
  pointer(canvas(), "pointerup", 175, 140);
  expect(replace.mock.calls[0][0].elements[0]).toMatchObject({
    x: 165,
    y: 130,
  });
});
it.each(["resize", "rotate"])(
  "finishes a %s through its real handle",
  (mode) => {
    render();
    const handle = canvas().querySelector(
      mode === "resize" ? '[data-resize="se"]' : '[data-handle="rotate"]',
    )!;
    pointer(handle, "pointerdown", 250, 200);
    pointer(canvas(), "pointerup", 280, 200);
    expect(replace).toHaveBeenCalledTimes(1);
    const next = replace.mock.calls[0][0].elements[0];
    if (mode === "resize") expect(next.width).toBe(130);
    else expect(next.rotation).not.toBe(0);
  },
);

it("keeps template and document history separate and consumes undo on the pending gesture first", () => {
  const initial = {
    id: "deck",
    revision: 1,
    title: "deck",
    document: { ...newDeck(), slides: [slide] },
  } as Project;
  const definition = editableDefinition(studioDefinition());
  const original = canvasScene(definition, "content");
  const first = original.elements[0];
  function Both() {
    const draft = usePresentationDraft(initial, () => {});
    const history = usePresentationHistory({
      draft,
      blocked: false,
      scopeKey: slide.id,
      onRestore: () => {},
    });
    const template = useTemplateHistory(definition);
    const gesture = useRef<(() => boolean) | null>(null);
    const doc = draft.draft.document.slides[0];
    const master = canvasScene(template.value, "content");
    return (
      <>
        <section
          ref={history.root}
          {...history.bindings}
          onKeyDownCapture={history.keyDown}
        >
          <SlideCanvas
            {...props}
            slide={doc}
            replace={(next) =>
              draft.commit((d) => ({
                ...d,
                document: { ...d.document, slides: [next] },
              }))
            }
            historyGesture={history.cancelGesture}
          />
          <output>{doc.elements[0].x}</output>
        </section>
        <section>
          <SlideCanvas
            {...props}
            slide={master}
            size={template.value}
            selected={[first.id]}
            historyGesture={gesture}
            replace={(next) =>
              template.commit(commitCanvas(template.value, "content", next))
            }
          />
          <output>{master.elements[0].x}</output>
          <button onClick={template.undo} disabled={!template.canUndo}>
            撤销模板
          </button>
        </section>
      </>
    );
  }
  act(() => root.render(<Both />));
  const positions = () =>
    [...host.querySelectorAll("output")].map((o) => Number(o.value));
  const master = host.querySelectorAll(".presentation-canvas")[1];
  const target = master.querySelector('[data-element-id="' + first.id + '"]')!;
  begin();
  pointer(canvas(), "pointerup", 185, 155);
  expect(positions()).toEqual([175, first.x]);
  pointer(target, "pointerdown", first.x, first.y);
  pointer(master, "pointermove", first.x + 10, first.y);
  pointer(master, "pointerup", first.x + 25, first.y);
  expect(positions()).toEqual([175, first.x + 25]);
  begin();
  key(canvas(), "z");
  pointer(canvas(), "pointerup", 210, 170);
  expect(positions()).toEqual([175, first.x + 25]);
  key(canvas(), "z");
  expect(positions()).toEqual([150, first.x + 25]);
  act(() => {
    host.querySelector<HTMLButtonElement>("section > button")!.click();
  });
  expect(positions()).toEqual([150, first.x]);
});

it("restores group scope after a blank-area marquee is cancelled", () => {
  const second = newElement("rect", { id: "second", x: 330 });
  const grouped = groupSelection(
    { ...slide, elements: [element, second] },
    ["item", "second"],
    "group",
    null,
  );
  const onGroupScopeChange = vi.fn();
  render({ slide: grouped, groupScope: "group", onGroupScopeChange });
  pointer(canvas(), "pointerdown", 10, 10);
  expect(onGroupScopeChange).toHaveBeenCalledWith(null, []);
  render({ groupScope: null, selected: [] });
  pointer(canvas(), "pointermove", 30, 30);
  pointer(canvas(), "pointercancel", 30, 30);
  expect(onGroupScopeChange).toHaveBeenLastCalledWith("group", ["item"]);
  expect(replace).not.toHaveBeenCalled();
});

it("enters text editing on a double click but not after a drag", () => {
  render();
  function click(detail: number, dx = 0) {
    pointer(item(), "pointerdown", 161, 130);
    pointer(canvas(), "pointerup", 161 + dx, 130);
    act(() => {
      item().dispatchEvent(new MouseEvent("click", { bubbles: true, detail }));
    });
  }
  const double = () =>
    act(() => {
      item().dispatchEvent(
        new MouseEvent("dblclick", { bubbles: true, detail: 2 }),
      );
    });
  click(1);
  click(2);
  double();
  expect(props.setEditing).toHaveBeenLastCalledWith("item");
  click(1, 10);
  click(2);
  double();
  expect(props.setEditing).toHaveBeenLastCalledWith(null);
});

it("snaps to the slide center, then releases the snap with Alt without a second commit", () => {
  render();
  pointer(item(), "pointerdown", 160, 130);
  pointer(canvas(), "pointermove", 599, 130, 1, false);
  expect(transient.mock.calls.at(-1)?.[0].elements[0].x).toBe(590);
  act(() => {
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Alt" }));
  });
  expect(transient.mock.calls.at(-1)?.[0].elements[0].x).toBe(589);
  pointer(canvas(), "pointerup", 599, 130);
  expect(replace).toHaveBeenCalledTimes(1);
  expect(replace.mock.calls[0][0].elements[0].x).toBe(589);
});
