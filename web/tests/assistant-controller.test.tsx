// @vitest-environment jsdom
import { act } from "react";
import { createRoot, type Root } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { AccountSessionContext } from "@features/accounts";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { AmadeusWindow } from "@features/amadeus/Window";
import {
  AmadeusPageContext,
  createPageBridge,
} from "@features/amadeus/PageContext";
import type { useAmadeusController } from "@features/amadeus/useAmadeusController";
import type { SavedQuestion } from "@fpl/core-ui/assistant-model";

type Controller = ReturnType<typeof useAmadeusController>;
let controller: Controller;
const api = vi.hoisted(() => vi.fn());
vi.mock("@platform/api/client", () => ({
  api: { GET: async () => ({ local_browser: false }) },
  unwrap: (value: unknown) => value,
  fetchApiJson: api,
  requestApi: vi.fn(),
  fetchApiBlob: vi.fn(),
  ApiError: Error,
}));
vi.mock("@features/applications", () => ({ APPLICATION_DEFINITIONS: [] }));
vi.mock("@features/code-agents", () => ({
  getAgents: async () => ({
    items: [{ id: "codex", available: true, model_catalog: "preset" }],
  }),
}));
vi.mock("@features/amadeus/Avatar", () => ({ AmadeusAvatar: () => null }));
vi.mock("@features/amadeus/ProjectPicker", () => ({
  ProjectPicker: () => null,
}));
vi.mock("@fpl/responsive-image/workshop-variants", () => ({
  imageVariants: {},
}));
// Keep the real account window, execution hook, transport and application controller.
vi.mock("@fpl/core-ui/assistant-ui", async (original) => ({
  ...(await original<typeof import("@fpl/core-ui/assistant-ui")>()),
  AssistantWindow: (props: { controller: Controller }) => {
    controller = props.controller;
    return null;
  },
}));
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
let root: Root;
let cache: QueryClient;
const question: SavedQuestion = {
  id: "q",
  run_id: "r",
  tool_call_id: "t",
  prompt: "?",
  options: [],
  allow_text: true,
  status: "pending",
  answer: null,
  created_at: "",
  updated_at: "",
};
const action = {
  id: "action",
  status: "pending",
  tool_name: "make_slide",
  arguments: {},
  arguments_sha256: "digest",
  run_id: "r",
};
const detail = (id: string) => ({
  conversation: { id, agent_id: "codex", revision: 2, title: id },
  messages: [],
  actions: [action],
  questions: [question],
});
function reply(path: string, init?: RequestInit) {
  if (path === "/v1/amadeus/runs/active") return null;
  if (path === "/v1/amadeus/conversations")
    return { items: ["c", "d"].map((id) => detail(id).conversation) };
  if (path.endsWith("/runs") && !init?.method) return [];
  if (path.endsWith("/messages")) return detail("c");
  if (path.endsWith("/cancel")) return { id: "action", status: "cancelled" };
  if (path.endsWith("/c") || path.endsWith("/d")) return detail(path.slice(-1));
  return { items: [] };
}
const writes = () =>
  api.mock.calls
    .filter(([, init]) => init?.method === "POST")
    .map(([path]) => path);
async function show(owner: string) {
  const bridge = createPageBridge(owner, () => {});
  const session = { me: { user: { id: owner } } } as AccountSessionContext;
  await act(async () =>
    root.render(
      <QueryClientProvider client={cache}>
        <AmadeusPageContext.Provider value={bridge}>
          <AmadeusWindow session={session} />
        </AmadeusPageContext.Provider>
      </QueryClientProvider>,
    ),
  );
  expect(controller.detail?.conversation.id).toBe("c");
  return bridge;
}
beforeEach(() => {
  cache = new QueryClient();
  root = createRoot(document.createElement("div"));
  api
    .mockReset()
    .mockImplementation(async (...args: Parameters<typeof reply>) =>
      reply(...args),
    );
});
afterEach(async () => {
  await act(async () => root.unmount());
  cache.clear();
  sessionStorage.clear();
  localStorage.clear();
  vi.useRealTimers();
});

it("scopes drafts and selected projects to the window owner, cancelling only the targeted action", async () => {
  const oldBridge = await show("A");
  await act(async () => {
    await oldBridge.publishAmadeusContext({
      projectId: "deck",
      projectResource: "presentation",
      title: "slides",
    });
    controller.setDraft("private");
  });
  expect(controller.projects.map((p) => p.id)).toEqual(["deck"]);
  await act(async () => {
    await controller.cancelApproval("action");
  });
  expect(controller.actionExecution?.status).toBe("cancelled");
  const previous = controller;
  await show("B");
  expect(controller.draft).toBe("");
  expect(controller.projects).toEqual([]);
  expect(controller.actionExecution).toBeNull();
  await act(async () => {
    await oldBridge.publishAmadeusContext({
      projectId: "other",
      projectResource: "presentation",
    });
    await previous.send();
    await previous.cancelApproval("action");
    await previous.decideApproval("action", true);
  });
  expect(controller.projects).toEqual([]);
  expect(writes()).toEqual([
    "/v1/amadeus/conversations/c/actions/action/cancel",
  ]);
  await show("A");
  expect(controller.draft).toBe("private");
});

it("does not continue an old answer after leaving and reopening the same conversation", async () => {
  await show("A");
  const receipt = Promise.withResolvers<void>();
  api.mockImplementationOnce(() => receipt.promise);
  const previous = controller;
  let pending: Promise<void>;
  await act(async () => {
    pending = controller.answerQuestion(question, "yes", "");
  });
  await act(async () => {
    await controller.open("d");
  });
  await act(async () => {
    await controller.open("c");
  });
  await act(async () => {
    receipt.resolve();
    await pending;
    await previous.answerQuestion(question, "stale", "");
    await previous.reviseApproval("action", {}, "");
  });
  expect(writes()).toEqual(["/v1/amadeus/conversations/c/questions/q/answer"]);
});

it("does not dispatch a run when a message receipt arrives after conversation navigation", async () => {
  await show("A");
  await act(async () => controller.setDraft("first"));
  const receipt = Promise.withResolvers<ReturnType<typeof detail>>();
  api.mockImplementationOnce(() => receipt.promise);
  let pending: Promise<unknown>;
  await act(async () => {
    pending = controller.send();
  });
  await act(async () => {
    await controller.open("d");
  });
  await act(async () => {
    controller.setDraft("second");
    receipt.resolve(detail("c"));
    await pending;
  });
  expect(writes()).toEqual(["/v1/amadeus/conversations/c/messages"]);
  expect(controller.detail?.conversation.id).toBe("d");
  expect(controller.draft).toBe("second");
});

it("preserves the draft on an unknown submission and does not replay the write", async () => {
  vi.useFakeTimers();
  const bridge = await show("A");
  await act(async () => {
    await bridge.publishAmadeusContext({
      projectId: "deck",
      projectResource: "presentation",
      selection: { name: "private", value: "raw" },
    });
    controller.setDraft("draft");
  });
  api.mockImplementation(async (path: string, init?: RequestInit) => {
    if (path.endsWith("/runs") && init?.method === "POST")
      throw new Error("unknown");
    return reply(path, init);
  });
  await act(async () => {
    await controller.send();
    await vi.advanceTimersByTimeAsync(6000);
  });
  expect(writes()).toEqual([
    "/v1/amadeus/conversations/c/messages",
    "/v1/amadeus/conversations/c/runs",
  ]);
  const runBody = api.mock.calls.find(
    ([p, init]) => p.endsWith("/runs") && init?.method === "POST",
  )![1].body;
  const { context } = JSON.parse(runBody);
  expect(context).toMatchObject([{ projectId: "deck", accountId: "A" }]);
  expect(context[0]).not.toHaveProperty("selection");
  expect(controller.error).toContain("unknown");
  expect(controller.draft).toBe("draft");
});

it("does not submit a second successor when history already contains a continued interaction", async () => {
  await show("A");
  api.mockImplementation(async (path: string, init?: RequestInit) =>
    path.endsWith("/runs") && !init?.method
      ? [
          { run: { id: "r", status: "waiting_question" } },
          { run: { id: "follow-up", source_run_id: "r" } },
        ]
      : reply(path, init),
  );
  await act(async () => {
    await controller.answerQuestion(question, "yes", "");
  });
  expect(writes()).toEqual(["/v1/amadeus/conversations/c/questions/q/answer"]);
});

it("continues an answered plan once without consuming the user's unsent draft", async () => {
  const source = {
    run: {
      id: "r",
      conversation_id: "c",
      status: "waiting_question",
      mode: "plan",
    },
  };
  api.mockImplementation(async (path: string, init?: RequestInit) => {
    if (path.endsWith("/runs") && !init?.method) return [source];
    if (!path.endsWith("/runs") && !path.endsWith("/runs/follow-up"))
      return reply(path, init);
    return {
      run: {
        ...source.run,
        status: "completed",
        id: "follow-up",
        source_run_id: "r",
      },
    };
  });
  await show("A");
  await act(async () => controller.setDraft("keep this"));
  await act(async () => {
    await controller.answerQuestion(question, "yes", "");
  });
  expect(writes()).toEqual([
    "/v1/amadeus/conversations/c/questions/q/answer",
    "/v1/amadeus/conversations/c/runs",
  ]);
  const request = api.mock.calls.find(
    ([path, init]) => path.endsWith("/runs") && init?.method === "POST",
  )![1];
  expect(JSON.parse(request.body)).toMatchObject({
    mode: "plan",
    source_run_id: "r",
    references: [],
  });
  expect(controller.draft).toBe("keep this");
  expect(controller.error).toBe("");
});

it("rejects a detail or run history explicitly belonging to a different conversation", async () => {
  await show("A");
  api.mockImplementationOnce(async () => detail("c"));
  await act(async () => {
    await controller.open("d");
  });
  expect(controller.error).toContain("不属于当前对话");
  expect(controller.detail).toBeNull();
  api.mockImplementation(async (path: string, init?: RequestInit) =>
    path.endsWith("/d/runs")
      ? [{ run: { id: "other", conversation_id: "c", status: "completed" } }]
      : reply(path, init),
  );
  await act(async () => {
    await controller.open("d");
  });
  expect(controller.error).toContain("不属于当前对话");
  expect(controller.detail).toBeNull();
  expect(controller.runs).toEqual([]);
  expect(writes()).toEqual([]);
  await act(async () => {
    await controller.open("c");
  });
  expect(controller.detail?.conversation.id).toBe("c");
  expect(controller.error).toBe("");
});

it("does not replace the visible conversation with a foreign action poll", async () => {
  vi.useFakeTimers();
  let reads = 0;
  api.mockImplementation(async (path: string, init?: RequestInit) => {
    if (!path.endsWith("/c")) return reply(path, init);
    if (++reads === 1)
      return { ...detail("c"), actions: [{ ...action, status: "running" }] };
    if (reads === 2) return detail("d");
    return { ...detail("c"), actions: [{ ...action, status: "completed" }] };
  });
  await show("A");
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1200);
  });
  expect(controller.detail?.conversation.id).toBe("c");
  expect(controller.detail?.actions[0].status).toBe("running");
  await act(async () => {
    await vi.advanceTimersByTimeAsync(1200);
  });
  expect(controller.detail?.actions[0].status).toBe("completed");
  expect(writes()).toEqual([]);
});
