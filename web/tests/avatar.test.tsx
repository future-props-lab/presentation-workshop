// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { zipSync, strToU8 } from "fflate";
import { AmadeusAvatar } from "@features/amadeus/Avatar";

const graphics = vi.hoisted(() => ({
  init: vi.fn(),
  destroy: vi.fn(),
  render: vi.fn(),
  still: vi.fn(),
}));
vi.mock("@fpl/assistant-runtime/avatar-pixi", () => ({
  pixiAvatarRenderer: {
    createApplication: () => ({
      init: graphics.init,
      canvas: document.createElement("canvas"),
      renderer: { resize: vi.fn() },
      ticker: { stop: vi.fn() },
      stage: { addChild: vi.fn() },
      render: graphics.render,
      destroy: graphics.destroy,
    }),
    loadTexture: async () => ({}),
    renderStaticPose: graphics.still,
    createPoseMeshes: () => ({
      container: { scale: { set: vi.fn() }, position: { set: vi.fn() } },
      update: vi.fn(),
    }),
  },
}));

// Minimal synthetic asset. No character pack or external network is used.
function asset(incomplete = false) {
  const states = [
    "idle",
    "listening",
    "thinking",
    "tool",
    "success",
    "error",
    "paused",
  ];
  const manifest = {
    format: "fpllive2d",
    version: 3,
    document: {
      width: 256,
      height: 256,
      parameters: [],
      deformers: [],
      bones: [],
      parts: [{ id: "shape", assetId: "dot", vertices: [], opacity: 1 }],
      expressions: [{ id: "face", values: {} }],
      motions: [{ id: "move", tracks: [], duration: 1, fps: 1, loopEnd: 0 }],
      stateBindings: Object.fromEntries(
        states.map((key) => [key, { motionId: "move", expressionId: "face" }]),
      ),
    },
  };
  if (incomplete)
    manifest.document.parts.push({
      id: "missing",
      assetId: "absent",
      vertices: [],
      opacity: 1,
    });
  const bytes = zipSync({
    "manifest.json": strToU8(JSON.stringify(manifest)),
    "assets/dot.png": new Uint8Array([1]),
  });
  return new Response(Uint8Array.from(bytes));
}

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
let root: Root;
let container: HTMLDivElement;
let reduced: boolean;
const listeners = new Set<() => void>();
const read = vi.fn();
const revoke = vi.fn();
const frames = new Map<number, FrameRequestCallback>();
let sequence = 0;
beforeEach(() => {
  container = document.createElement("div");
  root = createRoot(container);
  reduced = false;
  vi.clearAllMocks();
  graphics.init.mockResolvedValue(undefined);
  graphics.still.mockResolvedValue("data:image/png;base64,AA");
  read.mockReset().mockImplementation(async () => asset());
  vi.stubGlobal("fetch", read);
  vi.stubGlobal("matchMedia", () => ({
    get matches() {
      return reduced;
    },
    addEventListener: (_: string, fn: () => void) => listeners.add(fn),
    removeEventListener: (_: string, fn: () => void) => listeners.delete(fn),
  }));
  vi.stubGlobal("requestAnimationFrame", (fn: FrameRequestCallback) => {
    frames.set(++sequence, fn);
    return sequence;
  });
  vi.stubGlobal("cancelAnimationFrame", (id: number) => frames.delete(id));
  vi.stubGlobal(
    "URL",
    class extends URL {
      static revokeObjectURL = revoke;
      static createObjectURL() {
        return "blob:synthetic";
      }
    },
  );
});

it("releases temporary URLs from an incomplete package and permits another read", async () => {
  read.mockResolvedValueOnce(asset(true));
  const avatar = <AmadeusAvatar sourceUrl="/incomplete" state="listening" />;
  await act(async () => root.render(avatar));
  expect(revoke).toHaveBeenCalledExactlyOnceWith("blob:synthetic");
  expect(picture().dataset.avatarRenderer).toBe("poster");
  expect(graphics.init).not.toHaveBeenCalled();
  await act(async () => root.render(null));
  await act(async () => root.render(avatar));
  await tick();
  expect(picture().dataset.avatarRenderer).toBe("model");
  expect(read).toHaveBeenCalledTimes(2);
});
afterEach(async () => {
  await act(async () => root.unmount());
  vi.unstubAllGlobals();
  expect(listeners.size).toBe(0);
  expect(frames.size).toBe(0);
});
const picture = () => container.querySelector<HTMLElement>('[role="img"]')!;
async function tick() {
  await act(async () => {
    for (const [id, fn] of [...frames]) {
      frames.delete(id);
      fn(performance.now() + 200);
    }
  });
}

it("shares pending work, aborts the last consumer, and ignores a late package after switching", async () => {
  const late = Promise.withResolvers<Response>();
  read.mockImplementationOnce(() => late.promise);
  const portrait = <AmadeusAvatar sourceUrl="/a" state="idle" />;
  await act(async () =>
    root.render(
      <>
        {portrait}
        <AmadeusAvatar sourceUrl="/a" state="idle" camera="stage" />
      </>,
    ),
  );
  expect(read).toHaveBeenCalledTimes(1);
  expect(read.mock.calls[0][1].credentials).toBe("same-origin");
  const signal = read.mock.calls[0][1].signal;
  await act(async () => root.render(<>{portrait}</>));
  expect(signal.aborted).toBe(false);
  await act(async () =>
    root.render(<AmadeusAvatar sourceUrl="/b" state="thinking" />),
  );
  expect(signal.aborted).toBe(true);
  await act(async () => late.resolve(asset()));
  await tick();
  expect(graphics.init).toHaveBeenCalledTimes(1);
  expect(picture().dataset.avatarRenderer).toBe("model");
  expect(picture().getAttribute("aria-label")).toBe("Amadeus：思考中");
  expect(picture().querySelector("canvas")?.getAttribute("aria-hidden")).toBe(
    "true",
  );
  await act(async () =>
    root.render(<AmadeusAvatar sourceUrl="/b" state="success" />),
  );
  expect(picture().getAttribute("aria-label")).toBe("Amadeus：已完成");
  expect(graphics.init).toHaveBeenCalledTimes(1);
  await act(async () => root.render(null));
  expect(graphics.destroy).toHaveBeenCalledTimes(1);
});

it("leaves reduced-motion idle on the poster and releases animation when the preference changes", async () => {
  reduced = true;
  await act(async () => root.render(<AmadeusAvatar state="idle" />));
  expect(read).not.toHaveBeenCalled();
  expect(picture().dataset.avatarRenderer).toBe("poster");
  await act(async () => root.render(<AmadeusAvatar state="tool" />));
  expect(graphics.still).toHaveBeenCalledTimes(1);
  expect(graphics.init).not.toHaveBeenCalled();
  await act(async () => {
    reduced = false;
    listeners.forEach((fn) => fn());
  });
  await tick();
  expect(picture().dataset.avatarRenderer).toBe("model");
  await act(async () => {
    reduced = true;
    listeners.forEach((fn) => fn());
  });
  expect(graphics.destroy).toHaveBeenCalledTimes(1);
  expect(picture().dataset.avatarRenderer).toBe("poster");
  expect(frames.size).toBe(0);
});

it("disposes an application initialized after unmount exactly once", async () => {
  const init = Promise.withResolvers<void>();
  graphics.init.mockReturnValueOnce(init.promise);
  await act(async () =>
    root.render(<AmadeusAvatar sourceUrl="/late-init" state="paused" />),
  );
  expect(graphics.init).toHaveBeenCalledTimes(1);
  await act(async () => root.render(null));
  await act(async () => init.resolve());
  expect(graphics.destroy).toHaveBeenCalledTimes(1);
  expect(graphics.render).not.toHaveBeenCalled();
});

it("falls back on rendering failure and recovers after a broken poster and package", async () => {
  graphics.render.mockImplementationOnce(() => {
    throw new Error("context lost");
  });
  await act(async () =>
    root.render(<AmadeusAvatar sourceUrl="/lost" state="error" />),
  );
  await tick();
  expect(picture().dataset.avatarRenderer).toBe("poster");
  expect(graphics.destroy).toHaveBeenCalledTimes(1);
  expect(frames.size).toBe(0);
  read.mockResolvedValueOnce(new Response(null, { status: 404 }));
  await act(async () =>
    root.render(<AmadeusAvatar sourceUrl="/retry" state="idle" />),
  );
  await act(async () => {
    picture().querySelector("img")!.dispatchEvent(new Event("error"));
  });
  expect(picture().dataset.avatarRenderer).toBe("placeholder");
  expect(picture().getAttribute("aria-label")).toBe("Amadeus：待命");
  await act(async () => root.render(null));
  await act(async () =>
    root.render(<AmadeusAvatar sourceUrl="/retry" state="idle" />),
  );
  await tick();
  expect(picture().dataset.avatarRenderer).toBe("model");
});

it("cancels a superseded still and never displays its late result", async () => {
  reduced = true;
  const stale = Promise.withResolvers<string>();
  graphics.still.mockReturnValueOnce(stale.promise);
  await act(async () =>
    root.render(<AmadeusAvatar sourceUrl="/synthetic-still" state="paused" />),
  );
  const signal: AbortSignal = graphics.still.mock.calls[0][5];
  expect(signal.aborted).toBe(false);
  await act(async () =>
    root.render(<AmadeusAvatar sourceUrl="/synthetic-still" state="tool" />),
  );
  expect(signal.aborted).toBe(true);
  const current = picture().querySelector("img")!.getAttribute("src");
  expect(current).toBe("data:image/png;base64,AA");
  await act(async () => stale.resolve("data:image/png;base64,BB"));
  expect(picture().querySelector("img")!.getAttribute("src")).toBe(current);
  expect(graphics.init).not.toHaveBeenCalled();
});
