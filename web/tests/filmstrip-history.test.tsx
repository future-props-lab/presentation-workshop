// @vitest-environment jsdom
import { act, useState } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { PresentationFilmstrip } from "../src/features/presentation-workshop/PresentationFilmstrip";
import { usePresentationDraft } from "../src/features/presentation-workshop/usePresentationDraft";
import { usePresentationHistory } from "../src/features/presentation-workshop/usePresentationHistory";
import type { Project } from "../src/features/presentation-workshop/types";
vi.mock("../src/features/presentation-workshop/SlideSurface", () => ({ SlidePreview: () => <span /> }));
vi.mock("../src/features/presentation-workshop/api", () => ({ saveProject: vi.fn(), createProject: vi.fn() }));
vi.mock("@platform/sync/resourceBroadcast", () => ({ publishResourceRevision: vi.fn() }));
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
const initial = {
  id: "history-fixture", revision: 1, title: "fixture",
  document: { version: 5, width: 1280, height: 720, slides: [
    { id: "first", title: "first", elements: [], notes: "first notes" },
    { id: "second", title: "second", elements: [], notes: "deleted notes" },
    { id: "third", title: "third", elements: [], notes: "third notes" },
  ] },
} as unknown as Project;
function Fixture() {
  const draft = usePresentationDraft(initial, () => {});
  const [active, setActive] = useState("second");
  const [chosen, setChosen] = useState(["second"]);
  const history = usePresentationHistory({ draft, blocked: false, scopeKey: active,
    onRestore: (location) => setActive(location.slideId) });
  const remove = (ids: string[]) => {
    draft.commit((d) => ({ ...d, document: { ...d.document,
      slides: d.document.slides.filter((s) => !ids.includes(s.id)) } }), "",
      { slideId: active, slideIndex: 1, selected: [] });
    setActive("first"); setChosen([]);
  };
  return <div ref={history.root} {...history.bindings} onKeyDownCapture={history.keyDown}>
    <PresentationFilmstrip deck={draft.draft.document} active={active}
      onSelect={setActive} pageSelection={chosen} setPageSelection={setChosen}
      onMove={() => {}} onCopy={() => {}} onAdd={() => {}}
      onDelete={(id) => remove([id])} onBatchDelete={remove} readOnly={false} />
    <output>{draft.draft.document.slides.map((s) => s.notes).join("|")}</output>
  </div>;
}
let host: HTMLDivElement, root: Root;
beforeEach(() => { host = document.createElement("div"); document.body.append(host); root = createRoot(host); act(() => root.render(<Fixture />)); });
afterEach(() => { act(() => root.unmount()); host.remove(); });
const button = (name: string) => host.querySelector<HTMLButtonElement>(`button[aria-label="${name}"]`)!;
const key = (value: string, shiftKey = false) => act(() => {
  document.activeElement!.dispatchEvent(new KeyboardEvent("keydown", { key: value, ctrlKey: true, shiftKey, bubbles: true, cancelable: true }));
});
it("keeps keyboard undo reachable immediately after deleting the focused page action", () => {
  const remove = button("删除幻灯片"); remove.focus();
  act(() => remove.click());
  expect(host.querySelector("output")!.textContent).toBe("first notes|third notes");
  key("z");
  expect(host.querySelector("output")!.textContent).toBe("first notes|deleted notes|third notes");
  key("z", true);
  expect(host.querySelector("output")!.textContent).toBe("first notes|third notes");
});
it("does not move focus out of another control when the filmstrip rerenders", () => {
  const field = document.createElement("input"); document.body.append(field); field.focus();
  act(() => root.render(<Fixture />));
  expect(document.activeElement).toBe(field); field.remove();
});
it("keeps undo reachable when a pointer click never focuses the delete button", () => {
  const remove = button("删除幻灯片");
  expect(document.activeElement).toBe(document.body);
  act(() => {
    remove.dispatchEvent(new MouseEvent("pointerdown", { bubbles: true }));
    remove.click();
  });
  key("z");
  expect(host.querySelector("output")!.textContent).toBe("first notes|deleted notes|third notes");
});
