import type { Slide, SlideElement } from "../../types";
import { newElement, newId } from "../../templates";
import { cloneFragment, appendFragment } from "../../scene/model";
import type { Definition, PageType } from "../model";
import type { Scope } from "../nativeScenes";
import { semanticRole } from "./canvasModel";

/** Template-only mutations; the caller owns permissions, history and selection. */
export function mapSelectedCanvasElements(
  canvas: Slide,
  selected: string[],
  update: (element: SlideElement) => SlideElement,
): Slide {
  return {
    ...canvas,
    elements: canvas.elements.map((e) => selected.includes(e.id) ? update(e) : e),
  };
}

export function removeCanvasSelection(
  canvas: Slide,
  definition: Definition,
  pageType: PageType,
  selected: string[],
  edgeId: string | null,
): Slide {
  if (edgeId) return {
    ...canvas,
    connections: canvas.connections?.filter((e) => e.id !== edgeId),
  };
  return {
    ...canvas,
    elements: canvas.elements.flatMap((e) =>
      !selected.includes(e.id) ? [e]
        : semanticRole(definition, pageType, e.id) ? [{ ...e, hidden: true }] : [],
    ),
  };
}

export function duplicateCanvasSelection(
  canvas: Slide, selected: string[], scope: Scope, makeId = newId,
) {
  const fragment = cloneFragment(canvas, selected, () => `${scope}:${makeId()}`);
  return { slide: appendFragment(canvas, fragment), selected: fragment.elements.map((e) => e.id) };
}

export function addCanvasElement(
  canvas: Slide, scope: Scope, kind: "text" | "rect" | "image",
  asset_id?: string, makeId = newId,
) {
  const e = newElement(kind, {
    id: `${scope}:${makeId()}`,
    name: kind === "text" ? "新增文字" : kind === "image" ? "固定图片" : "装饰形状",
    x: 64, y: 200,
    width: kind === "text" ? 380 : 180,
    height: kind === "text" ? 64 : 120,
    asset_id: asset_id ?? null,
    fill_opacity: kind === "text" ? 0 : 1,
  });
  return { slide: { ...canvas, elements: [...canvas.elements, e] }, selected: [e.id] };
}
