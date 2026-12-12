// @vitest-environment jsdom
import { act, StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import {
  useApplicationSession,
  applicationReturnPath,
  type ApplicationSessionOptions,
} from "@fpl/core-ui/auth";
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
const response = (value: unknown) => new Response(JSON.stringify(value));
const deferred = () => {
  let resolve!: (value?: unknown) => void;
  const promise = new Promise((resolveValue) => (resolve = resolveValue));
  return { promise, resolve };
};
const navigation = {
  returnTo(path: string) {
    history.replaceState(null, "", path);
    return "same-document" as const;
  },
  signIn: vi.fn(),
};
function mount() {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  let session: any;
  function Consumer({ options }: { options: ApplicationSessionOptions }) {
    session = useApplicationSession({ ...options, navigation });
    return <output>{session.me?.user.id || "anonymous"}</output>;
  }
  return {
    host,
    root,
    Consumer,
    get session() {
      return session;
    },
    async close() {
      await act(() => root.unmount());
      host.remove();
      sessionStorage.clear();
      history.replaceState(null, "", "/");
    },
  };
}
it("exchanges a callback once under StrictMode and restores the declared in-app location", async () => {
  const view = mount(),
    pending = deferred(),
    request = vi.fn(async (path: string) => {
      if (path === "/v1/app/session") {
        await pending.promise;
        return response({});
      }
      return response({ user: { id: "owner" } });
    });
  history.replaceState(
    null,
    "",
    "/apps/auth/callback#code=synthetic&state=synthetic-state",
  );
  sessionStorage.setItem(
    "fpl-auth-return:app",
    "/core/integrations?kind=application-plugin",
  );
  try {
    await act(async () =>
      view.root.render(
        <StrictMode>
          <view.Consumer
            options={{
              application: "app",
              entryPath: "/apps/app",
              expiredEvent: "auth-expired",
              request,
            }}
          />
        </StrictMode>,
      ),
    );
    expect(
      request.mock.calls.filter(([path]) => path === "/v1/app/session"),
    ).toHaveLength(1);
    await act(async () => pending.resolve());
    expect(view.host.textContent).toBe("owner");
    expect(view.session.checking).toBe(false);
    expect(location.pathname + location.search).toBe(
      "/core/integrations?kind=application-plugin",
    );
    expect(location.hash).toBe("");
  } finally {
    await view.close();
  }
});
it("old callback completion cannot navigate or authenticate a new application scope", async () => {
  const view = mount(),
    pending = deferred();
  history.replaceState(null, "", "/apps/auth/callback#code=old");
  const old = vi.fn(async (path: string) => {
      if (path === "/v1/app/session") await pending.promise;
      return response({ user: { id: "old" } });
    }),
    fresh = vi.fn(async () => response({ user: { id: "new" } }));
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer
          options={{
            application: "old",
            entryPath: "/apps/old",
            expiredEvent: "expired",
            request: old,
          }}
        />,
      ),
    );
    history.replaceState(null, "", "/apps/new");
    await act(async () =>
      view.root.render(
        <view.Consumer
          options={{
            application: "new",
            entryPath: "/apps/new",
            expiredEvent: "expired",
            request: fresh,
          }}
        />,
      ),
    );
    await act(async () => pending.resolve());
    expect(view.host.textContent).toBe("new");
    expect(location.pathname).toBe("/apps/new");
    expect(
      old.mock.calls.filter(([path]) => path === "/v1/auth/me"),
    ).toHaveLength(0);
  } finally {
    await view.close();
  }
});
it("late identity refresh cannot undo an expired scope or explicit sign-out", async () => {
  const view = mount(),
    pending = deferred();
  let delayed = false;
  const request = vi.fn(async (path: string) => {
    if (path === "/v1/auth/me" && delayed) await pending.promise;
    return response(path === "/v1/auth/me" ? { user: { id: "owner" } } : {});
  });
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer
          options={{
            application: "app",
            entryPath: "/apps/app",
            expiredEvent: "expired",
            request,
          }}
        />,
      ),
    );
    expect(view.host.textContent).toBe("owner");
    delayed = true;
    const refresh = view.session.refresh();
    await act(async () => {
      await view.session.logout();
    });
    expect(view.host.textContent).toBe("anonymous");
    await act(async () => {
      pending.resolve();
      await refresh;
    });
    expect(view.host.textContent).toBe("anonymous");
  } finally {
    await view.close();
  }
});
it("return navigation rejects external, API and callback paths", () => {
  for (const path of [
    "https://evil.invalid/",
    "//evil.invalid/",
    "/v1/private",
    "/apps/auth/callback",
  ])
    expect(applicationReturnPath(path, "/apps/app")).toBe("/apps/app");
  expect(applicationReturnPath("/apps/app/project?id=one", "/apps/app")).toBe(
    "/apps/app/project?id=one",
  );
});
it("stale refresh rejection cannot sign out a newer authenticated identity", async () => {
  const view = mount(),
    pending = deferred();
  let mode = "owner";
  const request = async () =>
    mode === "delayed"
      ? ((await pending.promise) as Response)
      : response({ user: { id: mode } });
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer
          options={{
            application: "app",
            entryPath: "/apps/app",
            expiredEvent: "expired",
            request,
          }}
        />,
      ),
    );
    mode = "delayed";
    const old = view.session.refresh().catch(() => {});
    mode = "new";
    await act(async () => view.session.refresh());
    expect(view.host.textContent).toBe("new");
    await act(async () => {
      pending.resolve(new Response("{}", { status: 401 }));
      await old;
    });
    expect(view.host.textContent).toBe("new");
  } finally {
    await view.close();
  }
});
it("hides the previous identity immediately while a replacement port is still loading", async () => {
  const view = mount(),
    pending = deferred(),
    old = async () => response({ user: { id: "old" } }),
    fresh = async () => (await pending.promise) as Response;
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer
          options={{
            application: "old",
            entryPath: "/apps/old",
            expiredEvent: "expired",
            request: old,
          }}
        />,
      ),
    );
    expect(view.host.textContent).toBe("old");
    await act(async () =>
      view.root.render(
        <view.Consumer
          options={{
            application: "new",
            entryPath: "/apps/new",
            expiredEvent: "expired",
            request: fresh,
          }}
        />,
      ),
    );
    expect(view.host.textContent).toBe("anonymous");
    expect(view.session.checking).toBe(true);
    await act(async () => pending.resolve(response({ user: { id: "new" } })));
    expect(view.host.textContent).toBe("new");
  } finally {
    await view.close();
  }
});
it("late sign-in URL cannot navigate a replacement application scope", async () => {
  const view = mount(),
    pending = deferred();
  navigation.signIn.mockClear();
  const old = async (path: string) =>
    path === "/v1/app/login"
      ? ((await pending.promise) as Response)
      : new Response("{}", { status: 401 });
  const fresh = async () => response({ user: { id: "new" } });
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer
          options={{
            application: "old",
            entryPath: "/apps/old",
            expiredEvent: "expired",
            request: old,
          }}
        />,
      ),
    );
    let login!: Promise<void>;
    await act(async () => {
      login = view.session.signIn();
    });
    expect(view.session.busy).toBe(true);
    await act(async () =>
      view.root.render(
        <view.Consumer
          options={{
            application: "new",
            entryPath: "/apps/new",
            expiredEvent: "expired",
            request: fresh,
          }}
        />,
      ),
    );
    await act(async () => {
      pending.resolve(
        response({ url: "http://127.0.0.1:9999/v1/identity/authorize" }),
      );
      await login;
    });
    expect(navigation.signIn).not.toHaveBeenCalled();
    expect(view.host.textContent).toBe("new");
    expect(view.session.busy).toBe(false);
  } finally {
    await view.close();
  }
});

const defaultScope = {
  application: "app",
  entryPath: "/apps/app",
  expiredEvent: "expired",
};

it("discards retained refresh and logout actions after switching A to B to A", async () => {
  const view = mount();
  let owner = "a";
  const request = vi.fn(async () => response({ user: { id: owner } }));
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer options={{ ...defaultScope, request }} />,
      ),
    );
    const retained = view.session;
    owner = "b";
    await act(async () => view.session.refresh());
    owner = "a";
    await act(async () => view.session.refresh());
    request.mockClear();
    await act(async () => {
      await retained.refresh();
      await retained.logout();
    });
    expect(request).not.toHaveBeenCalled();
    expect(view.host.textContent).toBe("a");
    const active = view.session;
    await view.close();
    await active.refresh();
    await active.logout();
    expect(request).not.toHaveBeenCalled();
  } finally {
    if (view.host.isConnected) await view.close();
  }
});

it("allows retry after expiry during sign-in and drops the previous login URL", async () => {
  const view = mount(),
    pending = deferred();
  navigation.signIn.mockClear();
  let count = 0;
  const request = async (path: string) => {
    if (path !== "/v1/app/login") return new Response("{}", { status: 401 });
    ++count;
    if (count === 1) await pending.promise;
    return response({ url: "http://127.0.0.1:9999/v1/identity/authorize" });
  };
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer options={{ ...defaultScope, request }} />,
      ),
    );
    const initial = view.session;
    let attempt!: Promise<void>;
    await act(async () => {
      attempt = initial.signIn();
    });
    expect(view.session.busy).toBe(true);
    await act(async () => {
      window.dispatchEvent(new Event("expired"));
    });
    expect(view.session.busy).toBe(false);
    await act(async () => initial.signIn());
    expect(count).toBe(1);
    await act(async () => view.session.signIn());
    await act(async () => {
      pending.resolve();
      await attempt;
    });
    expect(count).toBe(2);
    expect(navigation.signIn).toHaveBeenCalledTimes(1);
  } finally {
    pending.resolve();
    await view.close();
  }
});

it("does not log out a replacement application while the previous editor closes", async () => {
  const view = mount(),
    pending = deferred();
  const request = vi.fn(async () => response({ user: { id: "a" } }));
  const close = (event: Event) =>
    (event as CustomEvent).detail.pending.push(pending.promise);
  window.addEventListener("fpl:close-editor-session", close);
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer options={{ ...defaultScope, request }} />,
      ),
    );
    let attempt!: Promise<void>;
    request.mockClear();
    await act(async () => {
      attempt = view.session.logout();
    });
    const replacement = async () => response({ user: { id: "b" } });
    await act(async () =>
      view.root.render(
        <view.Consumer options={{ ...defaultScope, request: replacement }} />,
      ),
    );
    await act(async () => {
      pending.resolve(async () => {});
      await attempt;
    });
    expect(request).not.toHaveBeenCalled();
    expect(view.host.textContent).toBe("b");
  } finally {
    window.removeEventListener("fpl:close-editor-session", close);
    await view.close();
  }
});

it("serializes editor close and logout across repeated actions and focus", async () => {
  const view = mount(),
    pending = deferred();
  const request = vi.fn(async (path: string) => {
    if (path === "/v1/auth/logout") await pending.promise;
    return response({ user: { id: "a" } });
  });
  const close = vi.fn();
  window.addEventListener("fpl:close-editor-session", close);
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer options={{ ...defaultScope, request }} />,
      ),
    );
    request.mockClear();
    await act(async () => {
      const one = view.session.logout(),
        two = view.session.logout();
      window.dispatchEvent(new Event("focus"));
      await view.session.refresh();
      pending.resolve();
      await Promise.all([one, two]);
    });
    expect(close).toHaveBeenCalledTimes(1);
    expect(request.mock.calls.map(([path]) => path)).toEqual([
      "/v1/auth/logout",
    ]);
    expect(view.host.textContent).toBe("anonymous");
  } finally {
    window.removeEventListener("fpl:close-editor-session", close);
    await view.close();
  }
});

it("reopens a closed editor when sign-out fails and accepts another attempt", async () => {
  const view = mount(),
    resume = vi.fn(async () => {});
  let failed = true;
  const request = async (path: string) =>
    path === "/v1/auth/logout" && failed
      ? new Response("{}", { status: 503 })
      : response({ user: { id: "a" } });
  const close = (event: Event) =>
    (event as CustomEvent).detail.pending.push(Promise.resolve(resume));
  window.addEventListener("fpl:close-editor-session", close);
  try {
    await act(async () =>
      view.root.render(
        <view.Consumer options={{ ...defaultScope, request }} />,
      ),
    );
    await act(async () => {
      await expect(view.session.logout()).rejects.toThrow("请重试");
    });
    expect(resume).toHaveBeenCalledTimes(1);
    expect(view.host.textContent).toBe("a");
    failed = false;
    await act(async () => view.session.logout());
    expect(view.host.textContent).toBe("anonymous");
    expect(resume).toHaveBeenCalledTimes(1);
  } finally {
    window.removeEventListener("fpl:close-editor-session", close);
    await view.close();
  }
});
