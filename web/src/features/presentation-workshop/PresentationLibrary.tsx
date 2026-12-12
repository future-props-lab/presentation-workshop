import type { ReactNode } from "react";
import { LoadingState } from "@shared/ui/LoadingState";
import { ImportButton } from "./exchange/ImportButton";
import { useLayoutEffect, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Plus,
  Presentation,
  Copy,
  Pencil,
  Trash2,
  MoreHorizontal,
} from "lucide-react";
import { TextInputDialog, ConfirmDialog } from "@fpl/controls";
import {
  WorkshopAppChrome,
  WorkshopSearch,
} from "@shared/ui/WorkshopAppChrome";
import { deleteProject, getProject, listProjects, saveProject } from "./api";
import { presentationKeys } from "./queryKeys";
import { PresentationMenu } from "./PresentationMenu";
import {
  ProjectCreateRecovery,
  useProjectAction,
} from "@fpl/project-library/management";
import { usePresentationCreate } from "./usePresentationCreate";
import { PresentationPreviewCard } from "./PresentationPreviewCard";
import type { ProjectSummary } from "./types";

export function PresentationLibrary({
  utilities,
  onOpen,
  readOnly,
}: {
  utilities?: ReactNode;
  onOpen: (id: string) => void;
  readOnly: boolean;
}) {
  const [search, setSearch] = useState(""),
    [offset, setOffset] = useState(0),
    [error, setError] = useState("");
  const [busy, setBusy] = useState(false),
    [rename, setRename] = useState<ProjectSummary | "new" | null>(null),
    [remove, setRemove] = useState<ProjectSummary | null>(null);
  const cache = useQueryClient();
  const queryKey = presentationKeys.projects(search, offset);
  const query = useQuery({
    queryKey,
    queryFn: ({ signal }) => listProjects(search, offset, signal),
    refetchOnMount: "always",
    refetchOnWindowFocus: true,
  });
  // Keep the first page observed while filtering to verify an uncertain creation.
  // The observer does not fetch anything and retires with the account cache.
  useQuery({
    queryKey: presentationKeys.projects(),
    queryFn: ({ signal }) => listProjects("", 0, signal),
    enabled: false,
  });
  const { create, scope, fail, blocked } = usePresentationCreate(
    presentationKeys.projects(),
    !readOnly,
    (project) => onOpen(project.id),
    setError,
  );
  useLayoutEffect(() => {
    setRename(null);
    setRemove(null);
    setError("");
  }, [scope.owner, readOnly]);
  const copy = useProjectAction(
    { ...scope, queryKey },
    {
      mutationFn: async (id: string) => {
        const source = await getProject(id);
        if (source.id !== id) throw new Error("源文稿已变化，请刷新后重试。");
        return source;
      },
      onError: fail,
      onSuccess: (source) => create.mutate({ kind: "copy", source }),
    },
  );
  const creating = blocked || copy.isPending;
  const perform = async (action: () => Promise<void>) => {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await action();
      await cache.invalidateQueries({ queryKey: presentationKeys.all });
    } catch (e) {
      setError(e instanceof Error ? e.message : "操作失败");
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="presentation-library workshop-page workshop-projects-page">
      <WorkshopAppChrome
        utilities={utilities}
        showThemeToggle={false}
        title="我的演示文稿"
        actions={
          <>
            <WorkshopSearch
              label="搜索文稿"
              value={search}
              onChange={(value) => {
                setSearch(value);
                setOffset(0);
              }}
            />
            {!readOnly ? (
              <>
                <ImportButton onOpen={onOpen} />
                <button
                  type="button"
                  className="workshop-primary"
                  disabled={busy || creating}
                  onClick={() => setRename("new")}
                >
                  <Plus aria-hidden />
                  新建演示文稿
                </button>
              </>
            ) : null}
          </>
        }
      />
      <div className="presentation-library-content">
        <ProjectCreateRecovery create={create} />
        {error ? (
          <p role="alert" className="presentation-error">
            {error}
          </p>
        ) : null}
        {query.isPending ? (
          <LoadingState label="正在加载文稿…" variant="region" />
        ) : query.isError ? (
          <p role="alert">
            加载失败{" "}
            <button className="btn" onClick={() => void query.refetch()}>
              重试
            </button>
          </p>
        ) : null}
        <div className="presentation-project-grid">
          {query.data?.items.map((project) => (
            <article className="presentation-project-card" key={project.id}>
              <PresentationPreviewCard
                title={project.title}
                firstSlide={project.first_slide}
                size={{
                  width: project.width ?? 1280,
                  height: project.height ?? 720,
                }}
                projectId={project.id}
                actionLabel="打开文稿"
                onUse={() => onOpen(project.id)}
                className="presentation-project-open"
              />
              <div className="presentation-project-footer">
                <div className="presentation-project-info">
                  <button
                    type="button"
                    onClick={() => onOpen(project.id)}
                    aria-label={`打开 ${project.title}`}
                    title={project.title}
                  >
                    {project.title}
                  </button>
                  <p>
                    {project.slide_count} 页 ·{" "}
                    {new Date(project.updated_at).toLocaleDateString("zh-CN")}
                  </p>
                </div>
                {!readOnly ? (
                  <PresentationMenu
                    className="presentation-project-actions"
                    label={`文稿操作 ${project.title}`}
                    disabled={busy || creating}
                    actions={[
                      {
                        label: `重命名 ${project.title}`,
                        icon: <Pencil size={15} aria-hidden />,
                        onSelect: () => setRename(project),
                      },
                      {
                        label: `复制 ${project.title}`,
                        icon: <Copy size={15} aria-hidden />,
                        onSelect: () => {
                          if (create.running() || creating) return;
                          setError("");
                          copy.mutate(project.id);
                        },
                      },
                      {
                        label: `删除 ${project.title}`,
                        icon: <Trash2 size={15} aria-hidden />,
                        danger: true,
                        onSelect: () => setRemove(project),
                      },
                    ]}
                  >
                    <MoreHorizontal size={16} aria-hidden />
                  </PresentationMenu>
                ) : null}
              </div>
            </article>
          ))}
        </div>
        {query.isSuccess && query.data.total === 0 ? (
          <div className="presentation-library-empty">
            <Presentation size={44} />
            <h3>{search ? "没有找到匹配的文稿" : "从你的第一份演示开始"}</h3>
            <p>
              {search
                ? "试试其他关键词，或清空搜索查看全部文稿。"
                : readOnly
                  ? "当前账号还没有可浏览的演示文稿。"
                  : "点击上方新建或导入文稿，开始你的第一份演示。"}
            </p>
          </div>
        ) : null}
        {query.data && query.data.total > 24 ? (
          <nav className="presentation-pagination" aria-label="文稿分页">
            <button
              className="btn"
              disabled={!offset}
              onClick={() => setOffset(Math.max(0, offset - 24))}
            >
              上一页
            </button>
            <span>{offset / 24 + 1}</span>
            <button
              className="btn"
              disabled={offset + 24 >= query.data.total}
              onClick={() => setOffset(offset + 24)}
            >
              下一页
            </button>
          </nav>
        ) : null}
      </div>
      <TextInputDialog
        className="presentation-dialog presentation-dialog-small"
        open={rename !== null}
        title={rename === "new" ? "新建演示文稿" : "重命名文稿"}
        label="文稿名称"
        initialValue={rename && rename !== "new" ? rename.title : "未命名演示"}
        onCancel={() => setRename(null)}
        onConfirm={(title) => {
          const target = rename;
          setRename(null);
          if (readOnly || creating || copy.running() || !target) return;
          if (target === "new") {
            setError("");
            create.mutate({ kind: "blank", title });
            return;
          }
          void perform(async () => {
            const p = await getProject(target.id);
            await saveProject(
              p.id,
              { title: title.slice(0, 120), document: p.document },
              p.revision,
            );
          });
        }}
      />
      <ConfirmDialog
        className="presentation-dialog presentation-dialog-small"
        open={!!remove}
        title="删除演示文稿"
        description={`确定删除“${remove?.title ?? ""}”？文稿将永久删除，公共文件库中的图片会保留。`}
        pending={busy}
        confirmLabel="删除"
        onCancel={() => setRemove(null)}
        onConfirm={() =>
          perform(async () => {
            if (remove) await deleteProject(remove.id, remove.revision);
            setRemove(null);
          })
        }
      />
    </div>
  );
}
