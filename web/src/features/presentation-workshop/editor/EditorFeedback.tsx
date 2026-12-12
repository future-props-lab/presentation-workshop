import { useState } from "react";
import { ProjectCreateRecovery } from "@fpl/project-library/management";
import { presentationKeys } from "../queryKeys";
import { usePresentationCreate } from "../usePresentationCreate";
import type { PresentationSession } from "./usePresentationSession";
export function EditorFeedback({
  error,
  draft,
  report,
  setTitleDraft,
  select,
  setEditing,
  onOpen,
  projectId,
  readOnly,
}: {
  error: PresentationSession["error"];
  draft: PresentationSession["draft"];
  report: PresentationSession["report"];
  setTitleDraft: PresentationSession["setTitleDraft"];
  select: PresentationSession["select"];
  setEditing: PresentationSession["setEditing"];
  onOpen: (id: string) => void;
  projectId: string;
  readOnly: boolean;
}) {
  const [copyMessage, setCopyMessage] = useState("");
  const { create, blocked } = usePresentationCreate(
    presentationKeys.project(projectId),
    !readOnly && draft.state === "conflict",
    (copy, input) => {
      // Changes made after the first request must survive even a successful replay.
      if (
        input.kind !== "copy" ||
        draft.current() !== input.source ||
        draft.isComposing()
      ) {
        setCopyMessage(
          "副本已创建。当前文稿还有后续修改，请在文稿列表查看副本。",
        );
        return;
      }
      draft.adopt(copy);
      onOpen(copy.id);
    },
    setCopyMessage,
  );
  return (
    <>
      {" "}
      {error || draft.error ? (
        <div className="presentation-error" role="alert">
          {error || draft.error}
          {draft.state === "error" ? (
            <button
              className="btn"
              onClick={() =>
                void report(async () => {
                  await draft.flush();
                })
              }
            >
              重试保存
            </button>
          ) : null}
        </div>
      ) : null}
      {draft.state === "conflict" ? (
        <div className="presentation-conflict">
          文稿已在其他窗口更新，本地修改仍保留。
          <button
            className="btn"
            disabled={!draft.conflict || blocked}
            onClick={() => {
              if (draft.conflict) {
                setCopyMessage("");
                draft.adopt(draft.conflict);
                setTitleDraft(null);
                select([]);
                setEditing(null);
              }
            }}
          >
            加载服务器版本
          </button>
          {!readOnly && (
            <button
              className="btn"
              disabled={blocked}
              onClick={() => {
                setCopyMessage("");
                create.mutate({ kind: "copy", source: draft.current() });
              }}
            >
              另存为副本
            </button>
          )}
          {!readOnly && copyMessage && <span role="alert">{copyMessage}</span>}
          <ProjectCreateRecovery create={create} />
        </div>
      ) : null}
    </>
  );
}
