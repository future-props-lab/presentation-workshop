import { CanvasSketch } from "./editor/CanvasSketch";
import { canContainText } from "./textAdapter";
import { defaultRun } from "./templates";
import { CanvasGuides } from "./editor/CanvasGuides";
import {
  useEffect,
  useLayoutEffect,
  useRef,
  type PointerEvent,
  type ReactNode,
  type RefObject,
} from "react";
import type { Editor } from "@tiptap/react";
import { bounds } from "./geometry";
import { LayoutGuides } from "./LayoutGuides";
import { SlideSurface } from "./SlideSurface";
import { SlideTextEditor } from "./SlideTextEditor";
import {
  defaultPageSize,
  type PageSize,
  type Slide,
  type SlideElement,
} from "./types";
import type { Connection } from "./scene/model";
import { useConnectionDrag } from "./scene/useConnectionDrag";
import { useConnectionLabels } from "./scene/useConnectionLabels";
import { ConnectionHandles } from "./scene/ConnectionHandles";
import { groupAtHit } from "./scene/selection";
import { useSlideGesture } from "./useSlideGesture";
import { useSlideViewport } from "./useSlideViewport";

import { SelectionOverlay } from "./SelectionOverlay";
import { SelectionHandles } from "./SelectionHandles";
import { rotatedBounds } from "./selectionGeometry";

export function SlideCanvas({
  slide,
  selected,
  select,
  editing,
  setEditing,
  replace,
  onText,
  readOnly,
  zoom,
  onZoomChange,
  onScaleChange,
  selectionToolbar,
  cropOverlay,
  onReady,
  onComposition,
  historyGesture,
  groupScope = null,
  onGroupScopeChange,
  selectedConnection,
  onSelectConnection,
  referenceOverlay,
  onCanvasInteract,
  previewConnection,
  size = defaultPageSize,
  grid = false,
  rulers = false,
  drawMode,
  onDrawFinish,
  onDrawCancel,
  onFormulaEdit,
  boxSelect = false,
  assetUrls,
  onTransient,
  onBoxSelectEnd,
}: {
  assetUrls?: Record<string, string>;
  onTransient?: (slide: Slide | null) => void;
  size?: PageSize;
  grid?: boolean;
  rulers?: boolean;
  drawMode?: "pen" | "polygon" | null;
  onDrawFinish?: (element: SlideElement) => void;
  onDrawCancel?: () => void;
  onFormulaEdit?: (element: SlideElement) => void;
  boxSelect?: boolean;
  onBoxSelectEnd?: () => void;
  slide: Slide;
  onCanvasInteract?: () => void;
  previewConnection?: Connection;
  selected: string[];
  select: (ids: string[]) => void;
  editing: string | null;
  setEditing: (id: string | null) => void;
  replace: (slide: Slide) => void;
  onText: (
    id: string,
    paragraphs: SlideElement["paragraphs"],
    format?: boolean,
    height?: number,
  ) => void;
  readOnly: boolean;
  zoom: number | null;
  onZoomChange?: (zoom: number) => void;
  onScaleChange?: (scale: number) => void;
  selectionToolbar?: ReactNode;
  cropOverlay?: ReactNode;
  onReady: (editor: Editor | null) => void;
  onComposition: (active: boolean) => void;
  historyGesture?: RefObject<(() => boolean) | null>;
  groupScope?: string | null;
  onGroupScopeChange?: (scope: string | null, ids: string[]) => void;
  selectedConnection?: string | null;
  onSelectConnection?: (id: string) => void;
  referenceOverlay?: ReactNode;
}) {
  const host = useRef<HTMLDivElement>(null);
  const canvas = useRef<HTMLDivElement>(null);
  const sketchCancel = useRef<(() => boolean) | null>(null);
  const scale = useSlideViewport({
    host,
    canvas,
    zoom,
    size,
    onZoomChange,
    isZoomBlocked: () =>
      gesture.pressed() ||
      !!cropOverlay ||
      connectionDrag.active() ||
      connectionLabels.active(),
  });
  const connectionDrag = useConnectionDrag({
    slide,
    selected: selectedConnection,
    readOnly,
    canvas,
    scale,
    commit: replace,
  });
  const connectionLabels = useConnectionLabels({
    slide,
    selected: selectedConnection,
    readOnly,
    canvas,
    scale,
    commit: replace,
    select: (id) => {
      setEditing(null);
      onSelectConnection?.(id);
    },
    onComposition,
  });
  const gesture = useSlideGesture({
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
  });
  const { transient, gesturing, guides, routeError, marquee } = gesture;
  useEffect(() => {
    onTransient?.(transient);
  }, [transient, onTransient]);

  const baseDisplay = transient?.id === slide.id ? transient : slide;
  const edgePreview = connectionLabels.preview ?? connectionDrag.preview;
  const display = edgePreview
    ? {
        ...baseDisplay,
        connections: (baseDisplay.connections ?? []).map((c) =>
          c.id === edgePreview.id ? edgePreview : c,
        ),
      }
    : baseDisplay;
  useLayoutEffect(() => {
    onScaleChange?.(scale);
  }, [scale, onScaleChange]);
  const chosen = display.elements.filter(
    (e) => selected.includes(e.id) && !e.hidden,
  );
  const movable = chosen.filter((e) => !e.locked);
  const box =
    movable.length > 1
      ? rotatedBounds(movable)
      : movable.length
        ? bounds(movable)
        : null;
  const start = (event: PointerEvent<HTMLDivElement>, forceMarquee = false) => {
    if (!connectionDrag.active() && !connectionLabels.active())
      gesture.start(event, forceMarquee);
  };
  const cancelPointer = (event: PointerEvent<HTMLDivElement>) => {
    connectionLabels.cancel(event.pointerId);
    connectionDrag.cancel(event.pointerId);
    gesture.cancel(event.pointerId);
  };
  useLayoutEffect(() => {
    if (!historyGesture) return;
    historyGesture.current = () => {
      if (sketchCancel.current?.()) return true;
      if (connectionLabels.cancel()) return true;
      if (connectionDrag.cancel()) return true;
      if (gesture.cancel()) return true;
      if (!boxSelect) return false;
      onBoxSelectEnd?.();
      return true;
    };
    return () => {
      historyGesture.current = null;
    };
  });
  const active = display.elements.find(
    (e) => e.id === editing && canContainText(e.kind) && !e.locked,
  );
  return (
    <div
      className="presentation-canvas-area"
      data-popover-boundary
      ref={host}
      onPointerDown={(event) => {
        if (event.target === event.currentTarget && !drawMode && !cropOverlay) {
          const rect = event.currentTarget.getBoundingClientRect();
          const inside =
            event.clientX <
              rect.left + (event.currentTarget.clientWidth || rect.width) &&
            event.clientY <
              rect.top + (event.currentTarget.clientHeight || rect.height);
          if (inside) start(event, true);
        }
        if (
          event.button === 0 &&
          !(event.target as Element).closest(
            "[data-connection-id], [data-connection-editor]",
          )
        )
          onCanvasInteract?.();
      }}
    >
      <div
        className="presentation-canvas-viewport"
        style={{ width: size.width * scale, height: size.height * scale }}
      >
        <div
          ref={canvas}
          className="presentation-canvas"
          role="group"
          aria-label="幻灯片画布"
          tabIndex={0}
          style={{
            transform: `scale(${scale})`,
            width: size.width,
            height: size.height,
          }}
          onPointerDown={(event) => start(event)}
          onPointerMove={(event) => {
            if (connectionLabels.move(event)) return;
            if (!connectionDrag.move(event)) gesture.move(event);
          }}
          onPointerUp={(event) => {
            if (connectionLabels.finish(event)) return;
            if (connectionDrag.finish(event)) return;
            gesture.finish(event);
          }}
          onPointerCancel={cancelPointer}
          onLostPointerCapture={cancelPointer}
          onClick={(event) => gesture.rememberClick(event.detail)}
          onKeyDown={(e) => {
            if (e.key === "Escape" && connectionLabels.active()) {
              e.preventDefault();
              e.stopPropagation();
              connectionLabels.cancel();
              return;
            }
            if (e.key === "Escape" && boxSelect) {
              e.preventDefault();
              e.stopPropagation();
              if (gesture.active()) gesture.cancel();
              else onBoxSelectEnd?.();
              return;
            }
            if (e.key === "Escape" && drawMode) {
              e.preventDefault();
              e.stopPropagation();
              onDrawCancel?.();
              return;
            }
            if (e.key === "Escape" && connectionDrag.active()) {
              e.preventDefault();
              e.stopPropagation();
              connectionDrag.cancel();
              return;
            }
            if (e.altKey && e.key === "F10") {
              e.preventDefault();
              host.current
                ?.querySelector<HTMLButtonElement>('[role="toolbar"] button')
                ?.focus();
            }
            if (e.key === "Escape" && gesture.active()) {
              e.preventDefault();
              e.stopPropagation();
              gesture.cancel();
            }
          }}
          onDoubleClick={(event) => {
            const id = gesture.editTarget(event.target as HTMLElement);
            const element = slide.elements.find((e) => e.id === id);
            if (
              !readOnly &&
              id &&
              selected.length === 1 &&
              selected[0] === id &&
              !groupAtHit(slide, id, groupScope) &&
              element &&
              !element.locked &&
              (canContainText(element.kind) || element.kind === "formula")
            ) {
              if (element.kind === "formula") {
                onFormulaEdit?.(element);
                return;
              }
              if (!slide.elements.find((e) => e.id === id)?.paragraphs.length)
                onText(
                  id,
                  [
                    {
                      align: "left",
                      line_height: 1.3,
                      bullet: false,
                      numbered: false,
                      runs: [defaultRun("")],
                    },
                  ],
                  true,
                );
              setEditing(id);
            }
          }}
        >
          <CanvasGuides size={size} scale={scale} grid={grid} rulers={rulers} />
          <SlideSurface
            connectionLabelActions={
              readOnly ? undefined : connectionLabels.actions
            }
            assetUrls={assetUrls}
            size={size}
            slide={
              previewConnection
                ? {
                    ...display,
                    connections: [
                      ...(display.connections ?? []),
                      previewConnection,
                    ],
                  }
                : display
            }
            onMoveConnection={
              readOnly
                ? undefined
                : (event, edge) => {
                    if (edge.id !== previewConnection?.id)
                      connectionDrag.start(
                        event,
                        edge,
                        { kind: "move", index: 0 },
                        { x: 0, y: 0 },
                      );
                  }
            }
            onMoveConnectionKey={
              readOnly
                ? undefined
                : (event, edge) =>
                    connectionDrag.key(
                      event,
                      edge,
                      { kind: "move", index: 0 },
                      { x: 0, y: 0 },
                    )
            }
            editingId={editing}
            selectedConnection={selectedConnection}
            onSelectConnection={
              readOnly
                ? undefined
                : (id) => {
                    if (id !== previewConnection?.id) onSelectConnection?.(id);
                  }
            }
          >
            {connectionLabels.editor}
            {referenceOverlay}
            {active && !readOnly ? (
              <SlideTextEditor
                key={active.id}
                element={active}
                onChange={(p, format, height) =>
                  onText(active.id, p, format, height)
                }
                onComposition={onComposition}
                onReady={onReady}
                onExit={() => {
                  setEditing(null);
                  canvas.current?.focus({ preventScroll: true });
                }}
              />
            ) : null}
            {!editing && box && !readOnly ? (
              <SelectionHandles
                box={box}
                scale={scale}
                rotation={movable.length === 1 ? movable[0].rotation : 0}
              />
            ) : null}
            <LayoutGuides guides={guides} scale={scale} />
            {cropOverlay}
            {!readOnly &&
              selectedConnection &&
              selectedConnection !== previewConnection?.id &&
              display.connections?.find((c) => c.id === selectedConnection) && (
                <ConnectionHandles
                  slide={display}
                  edge={display.connections.find(
                    (c) => c.id === selectedConnection,
                  )!}
                  scale={scale}
                  drag={connectionDrag}
                />
              )}
          </SlideSurface>
          {boxSelect && !readOnly && !drawMode && !cropOverlay && (
            <div
              className="presentation-marquee-capture"
              aria-label="框选区域"
              onPointerDown={(event) => {
                event.stopPropagation();
                onCanvasInteract?.();
                start(event, true);
              }}
            />
          )}
          {marquee && (
            <div
              className="presentation-marquee"
              aria-hidden="true"
              style={{
                ...marquee,
                left: marquee.x,
                top: marquee.y,
                borderWidth: 1 / scale,
              }}
            />
          )}
          {drawMode && !readOnly && onDrawFinish && onDrawCancel && (
            <CanvasSketch
              mode={drawMode}
              size={size}
              onFinish={onDrawFinish}
              onCancel={onDrawCancel}
              cancelRef={sketchCancel}
            />
          )}
        </div>
      </div>
      {(routeError || connectionDrag.error) && (
        <div className="presentation-connection-drag-error" role="alert">
          {routeError || connectionDrag.error}
        </div>
      )}
      {!readOnly && !gesturing && chosen.length > 0 && selectionToolbar ? (
        <SelectionOverlay
          area={host}
          canvas={canvas}
          elements={chosen}
          scale={scale}
        >
          {selectionToolbar}
        </SelectionOverlay>
      ) : null}
    </div>
  );
}
