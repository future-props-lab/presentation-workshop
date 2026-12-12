// @vitest-environment jsdom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, it, vi } from "vitest";
import {
  amadeusTabKey,
  useAmadeusCapabilities,
  useAmadeusData,
  useAmadeusRun,
  type ConversationBridge,
} from "@fpl/assistant-runtime";

import type { Reference } from "@fpl/core-ui/assistant-model";

Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });

const cleanups: (() => Promise<void>)[] = [];
afterEach(async () => {
  for (const cleanup of cleanups.splice(0)) await cleanup();
  sessionStorage.clear();
  vi.useRealTimers();
});

function fixture(request: (path: string, init?: RequestInit) => Promise<unknown>) {
  const root = createRoot(document.createElement("div"));
  const onError = vi.fn();
  const showAvatarState = vi.fn();
  const noPick = () => {};
  const bridge: ConversationBridge = {
    amadeusContexts: async () => [],
    onAmadeusContexts: () => noPick,
    onAmadeusReference: () => noPick,
    publishAmadeusMutation: async () => {},
  };
  const ports = {
    service: "slides",
    fetchApiJson: <T,>(path: string, init?: RequestInit) => request(path, init) as Promise<T>,
    getAgents: async () => ({ items: [{ id: "codex", available: true, model_catalog: "preset" }] }),
    mergeReferences: (previous: Reference[]) => previous,
    approvalTarget: () => undefined,
    apiError: () => undefined,
  };
  let data: ReturnType<typeof useAmadeusData>;
  let run: ReturnType<typeof useAmadeusRun>;
  function Consumer({owner}: {owner: string}) {
    data = useAmadeusData(ports, {
      owner, bridge, standalone: false, onError, onPickFinished: noPick, isExecutingAction: () => false,
    });
    const capabilities = useAmadeusCapabilities(ports, owner, data.detail?.conversation, data.runs, onError);
    run = useAmadeusRun(ports, {
      owner, conversations: data, capabilities, setError: onError, showAvatarState,
      isImporting: () => false,
      resolveContexts: () => [{
        windowId: 1, focused: true, projectId: "deck", selection: {name: "note", value: "private"},
      }],
    });
    return null;
  }
  cleanups.push(async () => { await act(async () => root.unmount()); });
  return {
    show: async (owner: string) => { await act(async () => root.render(<Consumer owner={owner}/>)); },
    get data() { return data; },
    get run() { return run; },
    onError,
  };
}

it("ignores stale reads after owner changes and restores drafts only for the same account and service", async () => {
  let resolveList!: (result: unknown) => void;
  let signal: AbortSignal | null | undefined;
  const app = fixture(async (path, init) => {
    if (path === "/v1/amadeus/conversations" && !signal) {
      signal = init?.signal;
      return new Promise(resolve => {resolveList = resolve;});
    }
    if (path === "/v1/amadeus/runs/active") return null;
    return {items: []};
  });
  await app.show("A");
  await act(async () => app.data.setDraft("A-only"));
  expect(amadeusTabKey("A","embedded","slides")).toBe("amadeus-tab:v1:A:slides:embedded");
  await app.show("B");
  expect(signal?.aborted).toBe(true);
  await act(async () => resolveList({items:[{id:"A-private"}]}));
  expect(app.data.conversations).toEqual([]);
  expect(app.data.draft).toBe("");
  await app.show("A");
  expect(app.data.draft).toBe("A-only");
});

it("uses injected project context without raw selections and never replays an unconfirmed submission", async () => {
  vi.useFakeTimers();
  const conversation = {id:"c",agent_id:"codex",revision:2};
  const sent: unknown[] = [];
  const app = fixture(async (path, init) => {
    if (path === "/v1/amadeus/runs/active") return null;
    if (path === "/v1/amadeus/conversations") return {items:[conversation]};
    if (path.endsWith("/runs")) {
      if (!init?.body) return [];
      sent.push(JSON.parse(String(init.body)));
      throw new Error("receipt unknown");
    }
    if (path.startsWith("/v1/amadeus/conversations/c")) return {conversation,messages:[],actions:[]};
    return {items:[]};
  });
  await app.show("A");
  await act(async () => app.data.setDraft("send me"));
  await act(async () => app.run.send());
  await act(async () => { await vi.advanceTimersByTimeAsync(5000); });
  expect(sent).toEqual([expect.objectContaining({context:[{windowId:1, focused:true, projectId:"deck"}]})]);
  expect(app.data.draft).toBe("send me");
  expect(app.onError).toHaveBeenCalledWith(expect.stringContaining("receipt unknown"));
});

it("aborts recovered run polling when the active account changes", async () => {
  vi.useFakeTimers();
  const active = {run:{id:"run", conversation_id:"c",status:"running"}};
  let recover = true;
  let requests = 0;
  let signal: AbortSignal | null | undefined;
  const app = fixture(async (path, init) => {
    if (path === "/v1/amadeus/runs/active") return recover ? active : null;
    if (path.endsWith("/runs/run")) {
      requests++;
      signal = init?.signal;
      return active;
    }
    if (path.endsWith("/runs")) return [];
    if (path.endsWith("/conversations/c")) return {conversation:{id:"c"}, messages:[], actions:[]};
    return {items:[]};
  });
  await app.show("A");
  expect(requests).toBe(1);
  recover = false;
  await app.show("B");
  expect(signal?.aborted).toBe(true);
  await act(async () => { await vi.advanceTimersByTimeAsync(5000); });
  expect(requests).toBe(1);
  expect(app.run.activeRun).toBeNull();
});
