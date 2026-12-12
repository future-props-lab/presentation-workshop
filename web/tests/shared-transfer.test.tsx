// @vitest-environment jsdom
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const sequence: string[] = [];
function register(event: Event) {
  const { application, pending } = (event as CustomEvent).detail;
  sequence.push("begin:" + application);
  pending.push(Promise.resolve(() => sequence.push("release")));
}
const file = new File(["content"], "sample.png", { type: "image/png" });
const origin = "https://slides.test";
beforeEach(() => {
  sequence.length = 0;
  vi.stubEnv("VITE_API_BASE", origin);
  vi.stubGlobal("BroadcastChannel", undefined);
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      sequence.push(request.method + " " + request.url);
      return Response.json({ id: "ok" });
    }),
  );
  window.addEventListener("fpl:editor-request", register);
});
afterEach(() => {
  window.removeEventListener("fpl:editor-request", register);
  vi.unstubAllGlobals();
  vi.unstubAllEnvs();
});

it("registers an ordinary generated POST exactly once", async () => {
  const { createProject } =
    await import("../src/features/presentation-workshop/api");
  await createProject({} as Parameters<typeof createProject>[0]);
  expect(sequence).toEqual([
    "begin:dsh-presentation-workshop",
    "POST " + origin + "/v1/presentation-workshop/projects",
    "release",
  ]);
});
it("registers a generated multipart POST with its custom fetch exactly once", async () => {
  const { uploadImage } =
    await import("../src/features/presentation-workshop/api");
  await uploadImage(file);
  expect(sequence).toEqual([
    "begin:dsh-presentation-workshop",
    "POST " + origin + "/v1/files",
    "release",
  ]);
});
it("registers direct writes exactly once", async () => {
  const { requestApi } = await import("../src/platform/api/client");
  await requestApi("/v1/files", { method: "POST" });
  expect(sequence).toEqual([
    "begin:dsh-presentation-workshop",
    "POST " + origin + "/v1/files",
    "release",
  ]);
});

it("refuses a generated upload when acquiring the editor lease fails", async () => {
  const { uploadImage } =
    await import("../src/features/presentation-workshop/api");
  window.addEventListener(
    "fpl:editor-request",
    (event) => {
      (event as CustomEvent).detail.pending.push(
        Promise.reject(new Error("busy")),
      );
    },
    { once: true },
  );
  await expect(uploadImage(file)).rejects.toThrow("busy");
  expect(sequence).toEqual(["begin:dsh-presentation-workshop", "release"]);
  expect(fetch).not.toHaveBeenCalled();
});

it("registers binary export POST with its custom fetch and leaves GET unregistered", async () => {
  const { exportFile } =
    await import("../src/features/presentation-workshop/exchange/api");
  const { imageBlob } =
    await import("../src/features/presentation-workshop/api");
  await exportFile("demo", 1, "json", { onProgress: vi.fn() });
  await imageBlob("sample");
  expect(sequence).toEqual([
    "begin:dsh-presentation-workshop",
    "POST " + origin + "/v1/presentation-workshop/projects/demo/export/json",
    "release",
    "GET " + origin + "/v1/files/sample/content",
  ]);
});

it("leases one XHR upload and preserves the workshop CSRF header and credentials", async () => {
  const { uploadImage } =
    await import("../src/features/presentation-workshop/api");
  const progress = vi.fn();
  const headers = new Headers();
  let included = false;
  vi.stubGlobal(
    "XMLHttpRequest",
    class {
      upload = {};
      status = 200;
      statusText = "OK";
      response = JSON.stringify({ id: "done" });
      withCredentials = false;
      onload!: () => void;
      open(method: string, url: string) {
        sequence.push(method + " " + url);
      }
      setRequestHeader(name: string, value: string) {
        headers.set(name, value);
      }
      getAllResponseHeaders() {
        return "content-type: application/json";
      }
      send() {
        included = this.withCredentials;
        this.onload();
      }
    },
  );
  document.cookie = "dsh_presentation_workshop_csrf=host-token";
  try {
    expect(await uploadImage(file, { onProgress: progress })).toEqual({
      id: "done",
    });
    expect(sequence).toEqual([
      "begin:dsh-presentation-workshop",
      "POST " + origin + "/v1/files",
      "release",
    ]);
    expect(headers.get("X-CSRF-Token")).toBe("host-token");
    expect(included).toBe(true);
    expect(progress.mock.calls.map(([event]) => event.phase)).toEqual([
      "transferring",
      "completed",
    ]);
    expect(fetch).not.toHaveBeenCalled();
  } finally {
    document.cookie = "dsh_presentation_workshop_csrf=; max-age=0";
  }
});
