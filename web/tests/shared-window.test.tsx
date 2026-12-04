// @vitest-environment jsdom
import { act, createRef } from "react";
import { createRoot } from "react-dom/client";
import { expect, it, vi } from "vitest";
import {
  AssistantWindow,
  type AssistantWindowController,
  type AssistantWindowProps,
} from "@fpl/core-ui/assistant-ui";
Object.assign(globalThis, { IS_REACT_ACT_ENVIRONMENT: true });
function controller(): AssistantWindowController {
  const command = () => vi.fn(async () => {});
  return {
    busy: false,
    activeRun: null,
    canInsert: false,
    inserting: false,
    stopping: false,
    submitting: false,
    importing: false,
    draft: "",
    references: [],
    send: command(),
    stop: vi.fn(),
    agents: [],
    agentId: "codex",
    setAgentId: vi.fn(),
    models: [],
    modelId: "default",
    setModelId: vi.fn(),
    modelVariants: [],
    modelVariant: "",
    setModelVariant: vi.fn(),
    harnessEfforts: [],
    harnessEffort: "",
    harnessCatalogStatus: null,
    setHarnessEffort: vi.fn(),
    fastAvailable: false,
    fast: false,
    codexImageGeneration: false,
    setCodexImageGeneration: vi.fn(),
    mode: "agent",
    setFast: vi.fn(),
    reasoningEfforts: [],
    reasoningEffort: "",
    setReasoningEffort: vi.fn(),
    create: command(),
    setError: vi.fn(),
    detail: null,
    runs: [],
    saving: false,
    setMode: vi.fn(),
    setReferences: vi.fn(),
    setDraft: vi.fn(),
    bridge: {
      selectedAmadeusElements: vi.fn(() => []),
      locateAmadeusReference: vi.fn(async () => "found" as const),
      hideAmadeus: command(),
      setAmadeusPickMode: vi.fn(async () => true),
    },
    historyOpen: true,
    setHistoryOpen: vi.fn(),
    search: "",
    setSearch: vi.fn(),
    error: "",
    capabilitiesOpen: false,
    setCapabilitiesOpen: vi.fn(),
    toolApis: [],
    mcpServers: [],
    skills: [],
    loaded: [],
    setLoaded: vi.fn(),
    renameItem: null,
    setRenameItem: vi.fn(),
    renameTitle: "",
    setRenameTitle: vi.fn(),
    deleteItem: null,
    setDeleteItem: vi.fn(),
    filesOpen: false,
    setFilesOpen: vi.fn(),
    workFiles: [],
    filePreview: null,
    closeFilePreview: vi.fn(),
    scriptAvailable: false,
    registeredOperations: 0,
    previewReference: null,
    setPreviewReference: vi.fn(),
    avatarState: "idle",
    fileInputRef: createRef<HTMLInputElement>(),
    showAvatarState: vi.fn(),
    open: command(),
    openCapabilities: command(),
    decideApproval: command(),
    reviseApproval: command(),
    reviseArtifact: command(),
    answerQuestion: command(),
    continueRun: command(),
    rename: command(),
    remove: command(),
    importAttachments: command(),
    showFiles: command(),
    previewFile: command(),
    downloadFile: command(),
    startFromHistory: command(),
    scopedContexts: [],
    groups: [],
    projects: [],
    setProjects: vi.fn(),
    pinMessage: command(),
    forkMessage: vi.fn(async () => undefined),
  };
}
const Avatar: AssistantWindowProps["Avatar"] = ({ camera }) => (
  <span data-avatar={camera} />
);
const ProjectPicker: AssistantWindowProps["ProjectPicker"] = ({ onChange }) => (
  <button
    aria-label="替代项目选择器"
    onClick={() =>
      onChange([{ resource: "thought", id: "p", title: "独立项目" }])
    }
  />
);
function props(owner: string, controls = controller()): AssistantWindowProps {
  return {
    owner,
    writable: true,
    localBrowser: true,
    appearance: { url: "custom-avatar", name: "独立角色", notice: "" },
    controller: controls,
    media: { readBlob: vi.fn(async () => new Blob()) },
    Avatar,
    ProjectPicker,
    workshopImage: () => undefined,
    openFolder: vi.fn(async () => {}),
  };
}
it("uses injected presentation and commands while isolating window and account view state", async () => {
  const host = document.createElement("div");
  document.body.append(host);
  const root = createRoot(host);
  const left = props("a"),
    right = props("b");
  try {
    act(() =>
      root.render(
        <>
          <div data-left>
            <AssistantWindow {...left} />
          </div>
          <div data-right>
            <AssistantWindow {...right} />
          </div>
        </>,
      ),
    );
    const a = host.querySelector("[data-left]")!,
      b = host.querySelector("[data-right]")!;
    act(() =>
      a.querySelector<HTMLButtonElement>('[aria-label="展开数字人"]')!.click(),
    );
    expect(a.querySelector(".amadeus-stage")).not.toBeNull();
    expect(b.querySelector(".amadeus-stage")).toBeNull();
    expect(a.textContent).toContain("独立角色");
    act(() =>
      a
        .querySelector<HTMLButtonElement>('[aria-label="替代项目选择器"]')!
        .click(),
    );
    expect(left.controller.setProjects).toHaveBeenCalledWith([
      { resource: "thought", id: "p", title: "独立项目" },
    ]);
    expect(right.controller.setProjects).not.toHaveBeenCalled();
    await act(async () =>
      a.querySelector<HTMLButtonElement>('[aria-label="新建对话"]')!.click(),
    );
    expect(left.controller.create).toHaveBeenCalledTimes(1);
    expect(right.controller.create).not.toHaveBeenCalled();
    act(() =>
      root.render(
        <>
          <div data-left>
            <AssistantWindow {...props("c")} />
          </div>
          <div data-right>
            <AssistantWindow {...right} />
          </div>
        </>,
      ),
    );
    expect(a.querySelector(".amadeus-stage")).toBeNull();
    expect(b.querySelector(".amadeus-stage")).toBeNull();
  } finally {
    act(() => root.unmount());
    host.remove();
  }
});
