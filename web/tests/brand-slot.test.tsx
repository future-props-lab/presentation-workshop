// @vitest-environment jsdom
import { act, type ComponentProps } from "react";
import { createRoot } from "react-dom/client";
import { WorkshopShell } from "@fpl/core-ui/shell";
import { it, expect, vi } from "vitest";

it("renders the host's responsive brand, falls back on failure, and retries a new source", () => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  }));
  const rootElement = document.createElement("div");
  const root = createRoot(rootElement);
  function BrandImage({ src, ...props }: ComponentProps<"img">) {
    return <img {...props} src={"/app" + src} srcSet={"/app" + src + " 1x"} />;
  }
  const icon = () => <svg data-icon />;
  function show(brandImage: string) {
    const module = {
      definition: { name: "应用", id: "brand", icon, brandImage },
      shellConfig: { subtitle: "应用", navigation: [] },
    };
    act(() =>
      root.render(
        <WorkshopShell
          BrandImage={BrandImage}
          module={module}
          page="home"
          navigate={() => {}}
          onBack={() => {}}
        >
          内容
        </WorkshopShell>,
      ),
    );
  }
  try {
    show("/first.png");
    const image = rootElement.querySelector("img")!;
    expect(image.getAttribute("srcset")).toBe("/app/first.png 1x");
    expect(image.getAttribute("width")).toBe("34");
    expect(image.getAttribute("alt")).toBe("");
    act(() => image.dispatchEvent(new Event("error")));
    expect(rootElement.querySelector("[data-icon]")).not.toBeNull();
    show("/second.png");
    expect(rootElement.querySelector("img")?.getAttribute("src")).toBe(
      "/app/second.png",
    );
  } finally {
    act(() => root.unmount());
    vi.unstubAllGlobals();
  }
});
