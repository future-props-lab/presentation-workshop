// @vitest-environment jsdom
import { act, StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AccountPanel, type AccountCommands } from "@fpl/account-ui";
import { NavigationProtection, guardedNavigation } from "@fpl/navigation";

let root: ReturnType<typeof createRoot>;
beforeEach(() => {
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  vi.stubGlobal("matchMedia", () => ({ matches: false }));
  root = createRoot(document.createElement("div"));
});
afterEach(async () => {
  await act(async () => root.unmount());
  vi.unstubAllGlobals();
});

function commands(): AccountCommands {
  const emptyList = async () => ({ items: [] });
  const unexpected = async () => { throw new Error("unexpected account mutation"); };
  return {
    listAccountSessions: emptyList, listSecurityEvents: emptyList, listApiKeys: async () => [],
    revealApiKeySecret: unexpected, createApiKey: unexpected, reauthenticate: unexpected,
    revokeApiKey: unexpected, renewApiKey: unexpected, deleteApiKey: unexpected,
    revokeOtherSessions: unexpected, deleteAccountSession: unexpected, changePassword: unexpected,
    updateProfile: unexpected, deleteAvatar: unexpected,
  };
}

async function mount(api: AccountCommands, id: string, canWrite: boolean) {
  const user = { id, username: id, display_name: id, email: null, avatar_url: null, revision: 1 };
  const session = { me: { user }, refresh: vi.fn(), logout: vi.fn() };
  await act(async () => root.render(
    <StrictMode>
      <NavigationProtection>
        <AccountPanel hiddenEntries commands={api} session={session} canWrite={canWrite}
          LoadingState={() => null} ResponsiveImage={() => null} putAvatar={vi.fn()} />
      </NavigationProtection>
    </StrictMode>,
  ));
}

async function openAccount() {
  await act(async () => { window.dispatchEvent(new Event("future-props:open-account")); });
}

async function click(text: string) {
  const button = [...document.querySelectorAll("button")].find((b) => b.textContent === text);
  expect(button).toBeDefined();
  await act(async () => button!.click());
}

async function fill(selector: string, value: string) {
  const input = document.querySelector<HTMLInputElement>(selector)!;
  await act(async () => {
    Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, "value")!.set!.call(input, value);
    input.dispatchEvent(new Event("input", { bubbles: true }));
  });
}

it("drops a selected write scope when the host revokes permission", async () => {
  const api = commands();
  api.createApiKey = vi.fn(async () => ({ secret: "fixture" }));
  await mount(api, "one", true);
  await openAccount();
  await click("API 密钥");
  const write = document.querySelector<HTMLButtonElement>('[aria-label="允许写入当前账号"]')!;
  await act(async () => write.click());
  expect(write.getAttribute("aria-checked")).toBe("true");
  await mount(api, "one", false);
  expect(write.disabled).toBe(true);
  await fill('[aria-label="密钥名称"]', "demo");
  await click("创建密钥");
  expect(api.createApiKey).toHaveBeenCalledWith("demo", ["studio:read"], 90);
  expect(document.querySelector(".api-key-secret code")?.textContent).toBe("fixture");
  await click("个人资料");
  await click("API 密钥");
  expect(document.querySelector(".api-key-secret")).toBeNull();
});

it("isolates a late creation receipt after changing accounts", async () => {
  const old = commands();
  let finish!: (result: { secret: string }) => void;
  old.createApiKey = () => new Promise(resolve => { finish = resolve; });
  old.listApiKeys = vi.fn(async () => []);
  await mount(old, "one", true);
  await openAccount();
  await click("API 密钥");
  await fill('[aria-label="密钥名称"]', "old");
  await click("创建密钥");
  await mount(commands(), "two", false);
  expect(document.querySelector(".account-dialog")).toBeNull();
  await openAccount();
  await click("API 密钥");
  await act(async () => finish({ secret: "previous-owner" }));
  expect(document.querySelector(".api-key-secret")).toBeNull();
  expect(old.listApiKeys).toHaveBeenCalledTimes(1);
});

it("registers in the host navigation context and resumes only after confirmation", async () => {
  await mount(commands(), "one", false);
  await openAccount();
  await fill('.account-profile-field input:not([disabled])', "draft");
  const proceed = vi.fn();
  await act(async () => { expect(guardedNavigation(proceed)).toBe(true); });
  expect(proceed).not.toHaveBeenCalled();
  await click("取消");
  await act(async () => { expect(guardedNavigation(proceed)).toBe(true); });
  await click("确认");
  expect(proceed).toHaveBeenCalledTimes(1);
  expect(document.querySelector(".account-dialog")).toBeNull();
});
