import { useQueryClient, type QueryKey } from "@tanstack/react-query";
import { useProjectCreate } from "@fpl/project-library/management";
import { useAccountId } from "@platform/auth/AccountAccess";
import { createProject, getProject } from "./api";
import { fromTemplate, fromExample } from "./master/api";
import { presentationKeys } from "./queryKeys";
import { newDeck } from "./templates";
import type { Draft, Project } from "./types";

type Input =
  | { kind: "blank"; title: string }
  | { kind: "copy"; source: Draft }
  | {
      kind: "template" | "example";
      id: string;
      revision: number;
      title: string;
    };

function prepare(input: Input, operationId: string) {
  if (input.kind !== "blank" && input.kind !== "copy") {
    const { kind, id, revision, title } = input;
    const submit = kind === "template" ? fromTemplate : fromExample;
    return () => submit(id, revision, title, operationId);
  }
  const body =
    input.kind === "copy"
      ? {
          title: input.source.title.slice(0, 110) + "（副本）",
          document: structuredClone(input.source.document),
        }
      : { title: input.title.slice(0, 120), document: newDeck("cover") };
  return () => createProject(body, operationId);
}

export function usePresentationCreate(
  queryKey: QueryKey,
  enabled: boolean,
  onOpen: (project: Project, input: Input) => void,
  setError: (message: string) => void,
) {
  const owner = useAccountId();
  const scope = { owner, enabled: enabled && !!owner, queryKey };
  const client = useQueryClient();
  const refresh = () => {
    const queryKey = presentationKeys.projectLists;
    void client.cancelQueries({ queryKey });
    void client.invalidateQueries({ queryKey });
  };
  const fail = (error: unknown) =>
    setError(error instanceof Error ? error.message : "创建文稿失败");
  const create = useProjectCreate(
    scope,
    { prepare, reload: getProject },
    {
      onSuccess(project, input) {
        refresh();
        onOpen(project, input);
      },
      onUnconfirmed: refresh,
      onError: fail,
    },
  );
  return {
    create,
    scope,
    fail,
    blocked: create.isPending || create.needsReview,
  };
}
