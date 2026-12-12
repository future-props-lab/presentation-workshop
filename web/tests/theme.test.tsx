// @vitest-environment jsdom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ThemeToggle } from "@fpl/theme/react";

let root: ReturnType<typeof createRoot>;
let node: HTMLDivElement;
let dark = false;
const listeners = new Set<(value: { matches: boolean }) => void>();
const key = "future_props_theme";
beforeEach(() => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  localStorage.clear();
  document.documentElement.removeAttribute("data-theme-local-preference");
  dark = false;
  listeners.clear();
  vi.stubGlobal("matchMedia", () => ({
    matches: dark,
    addEventListener: (_: string, cb: (v: { matches: boolean }) => void) =>
      listeners.add(cb),
    removeEventListener: (_: string, cb: (v: { matches: boolean }) => void) =>
      listeners.delete(cb),
  }));
  node = document.createElement("div");
  document.body.append(node);
  root = createRoot(node);
});
afterEach(() => {
  act(() => root.unmount());
  node.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  localStorage.clear();
});
const mount = () =>
  act(() =>
    root.render(
      <>
        <ThemeToggle />
        <ThemeToggle compact />
      </>,
    ),
  );
const buttons = (mode: string) => [
  ...node.querySelectorAll<HTMLButtonElement>(`[aria-label="${mode}"]`),
];
const system = (value: boolean) =>
  act(() => {
    dark = value;
    for (const listener of [...listeners]) listener({ matches: value });
  });
it("updates every switch in the same document and persists only an explicit choice", () => {
  mount();
  expect(localStorage.getItem(key)).toBeNull();
  act(() => buttons("深色")[0].click());
  expect(buttons("深色").map((x) => x.getAttribute("aria-pressed"))).toEqual([
    "true",
    "true",
  ]);
  expect(document.documentElement.dataset.theme).toBe("dark");
  expect(localStorage.getItem(key)).toBe("dark");
  system(false);
  expect(document.documentElement.dataset.theme).toBe("dark");
});
it("treats invalid saved values as system preference and keeps following changes", () => {
  localStorage.setItem(key, "invalid");
  mount();
  system(true);
  expect(document.documentElement.dataset.theme).toBe("dark");
  expect(localStorage.getItem(key)).toBe("invalid");
});
it("follows the system again after a storage clear from another document", () => {
  localStorage.setItem(key, "dark");
  mount();
  act(() => {
    localStorage.clear();
    window.dispatchEvent(
      new StorageEvent("storage", { key: null, storageArea: localStorage }),
    );
  });
  expect(document.documentElement.dataset.theme).toBe("light");
  system(true);
  expect(document.documentElement.dataset.theme).toBe("dark");
});
it("keeps local switching usable when storage is blocked and releases media listeners", () => {
  vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
    throw Error("blocked");
  });
  vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
    throw Error("blocked");
  });
  mount();
  act(() => buttons("深色")[0].click());
  expect(buttons("深色").map((x) => x.getAttribute("aria-pressed"))).toEqual([
    "true",
    "true",
  ]);
  act(() => root.render(null));
  expect(listeners.size).toBe(0);
});

it.each(["read", "quota"])(
  "retains a local preference for later mounts when storage fails with %s",
  (mode) => {
    localStorage.setItem(key, "light");
    if (mode === "read")
      vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
        throw Error("blocked");
      });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw Error("quota");
    });
    mount();
    act(() => buttons("深色")[0].click());
    act(() =>
      root.render(
        <>
          <ThemeToggle />
          <ThemeToggle compact />
          <ThemeToggle />
        </>,
      ),
    );
    expect(document.documentElement.dataset.theme).toBe("dark");
    expect(buttons("深色").map((x) => x.getAttribute("aria-pressed"))).toEqual([
      "true",
      "true",
      "true",
    ]);
  },
);
it("ignores sessionStorage events with the same preference key", () => {
  mount();
  act(() => buttons("深色")[0].click());
  act(() =>
    window.dispatchEvent(
      new StorageEvent("storage", {
        key,
        newValue: "light",
        storageArea: sessionStorage,
      }),
    ),
  );
  expect(document.documentElement.dataset.theme).toBe("dark");
});
