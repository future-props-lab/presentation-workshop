// @vitest-environment jsdom
import { act } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import { useConversationAttachments } from "@fpl/core-ui/assistant-ui";
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
const response = (value: unknown) => new Response(JSON.stringify(value));
const deferred = () => {
  let resolve!: (value: any) => void;
  const promise = new Promise<any>((r) => (resolve = r));
  return { promise, resolve };
};
function mount(
  request: any,
  initial: any = { conversation: { id: "one" }, messages: [], actions: [] },
) {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  let hook: any,
    detail = initial,
    selection = 0;
  const addReference = vi.fn(),
    keepModelSelection = vi.fn(),
    setError = vi.fn(),
    refreshList = vi.fn(async () => []);
  const conversations = {
    get detail() {
      return detail;
    },
    getDetail: () => detail,
    captureSelection: () => {
      const current = selection;
      return () => current === selection;
    },
    adopt: (next: any) => {
      detail = next;
      selection++;
    },
    addReference,
    refreshList,
    references: [],
    selectionPending: () => false,
    selectionSignal: () => new AbortController().signal,
  };
  function Consumer() {
    hook = useConversationAttachments({
      owner: "synthetic-owner",
      conversations,
      request,
      keepModelSelection,
      setError,
    });
    return (
      <output>
        {hook.importing ? "importing" : hook.filePreview?.text || "idle"}
      </output>
    );
  }
  return {
    root,
    host,
    get hook() {
      return hook;
    },
    conversations,
    addReference,
    keepModelSelection,
    setError,
    select(next: any) {
      detail = next;
      selection++;
    },
    render: () => act(async () => root.render(<Consumer />)),
    close: async () => {
      await act(() => root.unmount());
      host.remove();
    },
  };
}
it("an old attachment receipt cannot add a reference to a replacement conversation", async () => {
  const pending = deferred(),
    request = vi.fn(async () => pending.promise),
    view = mount(request);
  try {
    await view.render();
    let operation!: Promise<void>;
    await act(async () => {
      operation = view.hook.importAttachments(
        [new File(["text"], "note.txt")],
        () => false,
      );
    });
    expect(view.host.textContent).toBe("importing");
    view.select({ conversation: { id: "two" }, messages: [], actions: [] });
    await view.render();
    await act(async () => {
      pending.resolve(
        response({ name: "note.txt", bytes: 4, kind: "imports" }),
      );
      await operation;
    });
    expect(view.addReference).not.toHaveBeenCalled();
    expect(view.setError.mock.calls).toEqual([[""]]);
    expect(view.host.textContent).toBe("idle");
    expect(request.mock.calls[0][0]).toBe(
      "/v1/amadeus/conversations/one/imports",
    );
  } finally {
    await view.close();
  }
});
it("a draft file import creates one conversation through the injected port and keeps model selection", async () => {
  const request = vi.fn(async (path: string, init: RequestInit) =>
    path === "/v1/amadeus/conversations"
      ? response({ id: "new", title: "New" })
      : response({
          name:
            (init.body as FormData).get("upload") instanceof File
              ? ((init.body as FormData).get("upload") as File).name
              : "note",
          bytes: 4,
          kind: "imports",
        }),
  );
  const view = mount(request, null);
  try {
    await view.render();
    await act(async () =>
      view.hook.importAttachments(
        [new File(["one"], "one.txt"), new File(["two"], "two.txt")],
        () => false,
      ),
    );
    expect(
      request.mock.calls.filter(
        ([path]) => path === "/v1/amadeus/conversations",
      ),
    ).toHaveLength(1);
    expect(view.keepModelSelection).toHaveBeenCalledExactlyOnceWith("new");
    expect(view.addReference).toHaveBeenCalledTimes(2);
    expect(
      view.addReference.mock.calls.map(([reference]) => reference.name),
    ).toEqual(["one.txt", "two.txt"]);
    expect(view.setError.mock.calls).toEqual([[""]]);
  } finally {
    await view.close();
  }
});
it("closing a preview cancels its read and a late response cannot reopen the inspector", async () => {
  const pending = deferred();
  let signal: AbortSignal | undefined;
  const view = mount(
    vi.fn(async (_path: string, init: RequestInit) => {
      signal = init.signal as AbortSignal;
      return pending.promise;
    }),
  );
  try {
    await view.render();
    let operation!: Promise<void>;
    await act(async () => {
      operation = view.hook.previewFile({
        kind: "imports",
        name: "note.txt",
        bytes: 4,
      });
    });
    expect(signal?.aborted).toBe(false);
    await act(async () => view.hook.closeFilePreview());
    expect(signal?.aborted).toBe(true);
    await act(async () => {
      pending.resolve(new Response("late preview"));
      await operation;
    });
    expect(view.hook.filePreview).toBeNull();
    expect(view.host.textContent).toBe("idle");
  } finally {
    await view.close();
  }
});
