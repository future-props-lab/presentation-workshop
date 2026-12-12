import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type PointerEvent,
  type RefObject,
} from "react";
import type { PageSize, Slide, SlideElement } from "./types";
import { bounds } from "./geometry";
import { canContainText } from "./textAdapter";
import { rotatedBounds, type ResizeHandle } from "./selectionGeometry";
import { updateScene } from "./scene/model";
import { layoutContext } from "./layoutObjects";
import {
  snapTranslation,
  snapResize,
  resizeSelection,
  type LayoutGuide,
  type SnapMemory,
} from "./layoutSnapping";
import {
  groupAtHit,
  selectionAtHit,
  marqueeSelection,
} from "./scene/selection";

type Gesture = {
  handle: ResizeHandle;
  pointer: number;
  startX: number;
  startY: number;
  base: Slide;
  ids: string[];
  selectedBefore: string[];
  scopeBefore: string | null;
  scope: string | null;
  additive: boolean;
  mode: "move" | "resize" | "rotate" | "marquee";
  box: ReturnType<typeof bounds>;
  context: ReturnType<typeof layoutContext>;
};

function rotateSlide(
  g: Gesture,
  p: { x: number; y: number },
  shiftKey: boolean,
): Slide {
  const cx = g.box.x + g.box.width / 2,
    cy = g.box.y + g.box.height / 2;
  let angle =
    ((Math.atan2(p.y - cy, p.x - cx) -
      Math.atan2(g.startY - cy, g.startX - cx)) *
      180) /
    Math.PI;
  if (shiftKey) angle = Math.round(angle / 15) * 15;
  const radians = (angle * Math.PI) / 180;
  return {
    ...g.base,
    elements: g.base.elements.map((e) => {
      if (!g.ids.includes(e.id)) return e;
      const ex = e.x + e.width / 2 - cx,
        ey = e.y + e.height / 2 - cy;
      return {
        ...e,
        x: cx + ex * Math.cos(radians) - ey * Math.sin(radians) - e.width / 2,
        y: cy + ex * Math.sin(radians) + ey * Math.cos(radians) - e.height / 2,
        rotation: (e.rotation + angle + 360) % 360,
      };
    }),
  };
}

// Snapped and unsnapped previews always start from the same immutable slide.
function transformSlide(
  g: Gesture,
  selected: SlideElement[],
  dx: number,
  dy: number,
  shiftKey: boolean,
) {
  const transformed =
    g.mode === "resize"
      ? resizeSelection(selected, dx, dy, g.handle, shiftKey)
      : selected.map((e) => ({
          ...e,
          x: Math.max(-10000, Math.min(10000, e.x + dx)),
          y: Math.max(-10000, Math.min(10000, e.y + dy)),
        }));
  const byId = new Map(transformed.map((e) => [e.id, e]));
  return updateScene(g.base, {
    ...g.base,
    elements: g.base.elements.map((e) => byId.get(e.id) ?? e),
  });
}

type SlideGestureOptions = {
  canvas: RefObject<HTMLDivElement | null>;
  slide: Slide;
  size: PageSize;
  scale: number;
  readOnly: boolean;
  selected: string[];
  select: (ids: string[]) => void;
  setEditing: (id: string | null) => void;
  replace: (slide: Slide) => void;
  groupScope: string | null;
  onGroupScopeChange?: (scope: string | null, ids: string[]) => void;
  boxSelect: boolean;
  onBoxSelectEnd?: () => void;
};

/** A canvas owns one ordinary gesture. Only its final geometry enters host history. */
export function useSlideGesture({
  canvas,
  slide,
  size,
  scale,
  readOnly,
  selected,
  select,
  setEditing,
  replace,
  groupScope,
  onGroupScopeChange,
  boxSelect,
  onBoxSelectEnd,
}: SlideGestureOptions) {
  const gesture = useRef<Gesture | null>(null);
  const preview = useRef<Slide | null>(null);
  const rawPreview = useRef<Slide | null>(null);
  const snapMemory = useRef<SnapMemory>([]);
  const lastHit = useRef<string | null>(null);
  const press = useRef<{
    pointer: number;
    x: number;
    y: number;
    moved: boolean;
    canEdit: boolean;
    drill: ReturnType<typeof selectionAtHit>["drill"];
  } | null>(null);
  const textClick = useRef({ id: null as string | null, ready: false });
  const lastPressCanEdit = useRef(false);
  const [transient, setTransient] = useState<Slide | null>(null);
  const [gesturing, setGesturing] = useState(false);
  const [guides, setGuides] = useState<LayoutGuide[]>([]);
  const [routeError, setRouteError] = useState("");
  const [marquee, setMarquee] = useState<{
    x: number;
    y: number;
    width: number;
    height: number;
  } | null>(null);

  const reset = useCallback(() => {
    const pending = press.current;
    press.current = null;
    gesture.current = null;
    if (pending && canvas.current?.hasPointerCapture?.(pending.pointer))
      canvas.current.releasePointerCapture(pending.pointer);
    setGesturing(false);
    preview.current = null;
    setTransient(null);
    setMarquee(null);
    setGuides([]);
    snapMemory.current = [];
    rawPreview.current = null;
  }, [canvas]);

  useLayoutEffect(() => {
    reset();
    lastHit.current = null;
    textClick.current = { id: null, ready: false };
    lastPressCanEdit.current = false;
    setRouteError("");
  }, [slide.id, readOnly, reset]);

  useEffect(() => {
    const releaseSnap = (event: KeyboardEvent) => {
      if (
        event.key !== "Alt" ||
        !gesture.current ||
        gesture.current.mode === "rotate"
      )
        return;
      setGuides([]);
      snapMemory.current = [];
      if (rawPreview.current) {
        preview.current = rawPreview.current;
        setTransient(rawPreview.current);
      }
    };
    window.addEventListener("keydown", releaseSnap);
    return () => window.removeEventListener("keydown", releaseSnap);
  }, []);
  const point = (event: PointerEvent) => {
    const rect = canvas.current!.getBoundingClientRect();
    return {
      x: (event.clientX - rect.left) / scale,
      y: (event.clientY - rect.top) / scale,
    };
  };
  const start = (event: PointerEvent<HTMLDivElement>, forceMarquee = false) => {
    if (
      event.button !== 0 ||
      gesture.current ||
      (event.target as HTMLElement).closest(".presentation-text-editor")
    )
      return;
    const element =
      forceMarquee || boxSelect
        ? undefined
        : slide.elements.find(
            (e) =>
              e.id ===
              (event.target as HTMLElement).closest<HTMLElement>(
                "[data-element-id]",
              )?.dataset.elementId,
          );
    lastHit.current = element?.id ?? null;
    const mode =
      forceMarquee || boxSelect
        ? undefined
        : ((event.target as HTMLElement).closest<HTMLElement>("[data-handle]")
            ?.dataset.handle as Gesture["mode"] | undefined);
    setEditing(null);
    setRouteError("");
    const additive = event.shiftKey || event.metaKey || event.ctrlKey;
    const hit = boxSelect
      ? { scope: groupScope, ids: additive ? selected : [], drill: null }
      : selectionAtHit(
          slide,
          selected,
          element?.id ?? null,
          groupScope,
          additive,
        );
    const ids = mode ? selected : hit.ids;
    const grouped =
      element &&
      slide.groups?.some((g) => (g.element_ids ?? []).includes(element.id));
    press.current = {
      pointer: event.pointerId,
      x: event.clientX,
      y: event.clientY,
      moved: false,
      canEdit:
        !mode &&
        !additive &&
        !readOnly &&
        !!element &&
        (canContainText(element.kind) || element.kind === "formula") &&
        !element.locked &&
        (!grouped ||
          (selected.length === 1 &&
            selected[0] === element.id &&
            !groupAtHit(slide, element.id, groupScope))),
      drill: !mode && !readOnly && onGroupScopeChange ? hit.drill : null,
    };
    if (!mode && hit.scope !== groupScope && !readOnly && onGroupScopeChange)
      onGroupScopeChange(hit.scope, ids);
    else select(ids);
    if (
      readOnly ||
      (!boxSelect && window.matchMedia("(max-width: 767px)").matches)
    )
      return;
    const elements = slide.elements.filter(
      (e) => ids.includes(e.id) && !e.locked,
    );
    if (
      element?.locked ||
      (element && slide.elements.some((e) => ids.includes(e.id) && e.locked)) ||
      (element && !elements.length)
    )
      return;
    event.preventDefault();
    canvas.current?.focus({ preventScroll: true });
    const p = point(event);
    gesture.current = {
      handle: ((event.target as HTMLElement).closest<HTMLElement>(
        "[data-resize]",
      )?.dataset.resize ?? "se") as ResizeHandle,
      pointer: event.pointerId,
      startX: p.x,
      startY: p.y,
      base: slide,
      context: layoutContext(slide, ids, mode ? groupScope : hit.scope, size),
      ids: elements.map((e) => e.id),
      selectedBefore: selected,
      scopeBefore: groupScope,
      scope: mode ? groupScope : hit.scope,
      additive,
      mode: mode ?? (element ? "move" : "marquee"),
      box: elements.length
        ? elements.length > 1
          ? rotatedBounds(elements)
          : bounds(elements)
        : { x: p.x, y: p.y, width: 0, height: 0 },
    };
    canvas.current?.setPointerCapture(event.pointerId);
  };
  const move = (event: PointerEvent<HTMLDivElement>) => {
    const pending = press.current;
    if (!pending || event.pointerId !== pending.pointer) return;
    if (!pending.moved) {
      if (Math.hypot(event.clientX - pending.x, event.clientY - pending.y) <= 4)
        return;
      pending.moved = true;
    }
    const g = gesture.current;
    if (!g || event.pointerId !== g.pointer) return;
    setGesturing(true);
    const p = point(event);
    const dx = p.x - g.startX,
      dy = p.y - g.startY;
    if (g.mode === "marquee") {
      const area = {
        x: Math.min(p.x, g.startX),
        y: Math.min(p.y, g.startY),
        width: Math.abs(dx),
        height: Math.abs(dy),
      };
      setMarquee(area);
      const found = marqueeSelection(g.base, area, g.scope);
      select(
        g.additive ? [...new Set([...g.selectedBefore, ...found])] : found,
      );
      return;
    }
    const selectedElements = g.base.elements.filter((e) =>
      g.ids.includes(e.id),
    );
    try {
      const transform = (x: number, y: number) =>
        transformSlide(g, selectedElements, x, y, event.shiftKey);
      const raw =
        g.mode === "rotate"
          ? updateScene(g.base, rotateSlide(g, p, event.shiftKey))
          : transform(dx, dy);
      rawPreview.current = raw;
      let following = raw;
      if (g.mode !== "rotate" && !event.altKey) {
        const snap =
          g.mode === "move"
            ? snapTranslation(
                rotatedBounds(selectedElements),
                dx,
                dy,
                g.context.others,
                g.context.container,
                scale,
                snapMemory.current,
              )
            : snapResize(
                selectedElements,
                dx,
                dy,
                g.handle,
                event.shiftKey,
                g.context.others,
                g.context.container,
                scale,
                snapMemory.current,
              );
        snapMemory.current = snap.memory;
        setGuides(snap.guides);
        if (snap.dx !== dx || snap.dy !== dy)
          following = transform(snap.dx, snap.dy);
      } else {
        setGuides([]);
        snapMemory.current = [];
      }
      preview.current = following;
      setTransient(following);
      setRouteError("");
    } catch (e) {
      rawPreview.current = null;
      preview.current = null;
      setTransient(null);
      setGuides([]);
      snapMemory.current = [];
      setRouteError(e instanceof Error ? e.message : "无法调整走线");
    }
  };
  const settle = (cancel: boolean) => {
    const current = gesture.current;
    if (cancel && current?.mode === "marquee" && current.base.id === slide.id) {
      if (current.scopeBefore !== groupScope && onGroupScopeChange)
        onGroupScopeChange(current.scopeBefore, current.selectedBefore);
      else select(current.selectedBefore);
    }
    if (current?.mode === "marquee") onBoxSelectEnd?.();
    if (
      !cancel &&
      preview.current &&
      current &&
      preview.current.elements.some((e, i) => {
        const before = current.base.elements[i];
        return (
          e.x !== before.x ||
          e.y !== before.y ||
          e.width !== before.width ||
          e.height !== before.height ||
          e.rotation !== before.rotation
        );
      })
    )
      replace(preview.current);
    const pending = press.current;
    lastPressCanEdit.current = !cancel && !!pending?.canEdit && !pending.moved;
    if (!cancel && pending && !pending.moved && pending.drill)
      onGroupScopeChange?.(pending.drill.scope, pending.drill.ids);
    reset();
  };

  const finish = (event: PointerEvent<HTMLDivElement>) => {
    if (press.current?.pointer !== event.pointerId) return;
    // The final sample can cross the drag threshold even without pointermove.
    move(event);
    settle(false);
  };
  const cancel = (pointer?: number) => {
    const pending = press.current;
    if (!pending || (pointer !== undefined && pointer !== pending.pointer))
      return false;
    settle(true);
    return true;
  };
  useEffect(() => {
    const cancelOnBlur = () => {
      cancel();
    };
    window.addEventListener("blur", cancelOnBlur);
    return () => window.removeEventListener("blur", cancelOnBlur);
  });

  return {
    start,
    move,
    finish,
    cancel,
    active: () => gesture.current !== null,
    pressed: () => press.current !== null,
    transient,
    gesturing,
    guides,
    routeError,
    marquee,
    rememberClick(detail: number) {
      if (detail % 2 === 1)
        textClick.current = {
          id: lastHit.current,
          ready: lastPressCanEdit.current,
        };
    },
    editTarget(target: HTMLElement) {
      const id =
        target.closest<HTMLElement>("[data-element-id]")?.dataset.elementId ??
        lastHit.current;
      return textClick.current.id === id &&
        textClick.current.ready &&
        lastPressCanEdit.current
        ? id
        : null;
    },
  };
}
