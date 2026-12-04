import type { ReactNode } from "react";
import {
  createEditorSessionPort,
  EditorSessionProvider,
  editorSessionScope,
} from "@fpl/core-ui/lifecycle";
import { requestApi } from "@platform/api/client";

const port = createEditorSessionPort({
  application: "dsh-presentation-workshop",
  request: requestApi,
});
/** This application owns authentication and persistence; Core owns only the window protocol. */
export function ApplicationEditorSession({
  owner,
  children,
}: {
  owner: string;
  children: ReactNode;
}) {
  return (
    <EditorSessionProvider
      application="dsh-presentation-workshop"
      scope={editorSessionScope("dsh-presentation-workshop", owner)}
      port={port}
    >
      {children}
    </EditorSessionProvider>
  );
}
