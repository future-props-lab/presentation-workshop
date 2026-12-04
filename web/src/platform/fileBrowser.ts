import {
  browserFile,
  browserJson,
  createFileBrowserAdapter,
  referencedBrowserFileIds,
  type FileBrowserItem,
  type FileBrowserPage,
} from "@fpl/core-ui/files";
import { requestApi } from "@platform/api/client";
import type {Deck} from "@features/presentation-workshop/types";
import {presentationAssetIds} from "./presentationReferences";
type Row = Record<string, unknown>;
const read = <T>(path: string, signal?: AbortSignal) =>
  browserJson<T>(requestApi, path, { signal });
const write = (
  path: string,
  method: string,
  body?: unknown,
  signal?: AbortSignal,
) =>
  browserJson(requestApi, path, {
    method,
    signal,
    ...(body
      ? {
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(body),
        }
      : {}),
  });
const projects = async (signal?: AbortSignal) =>
  (
    await read<{ items: Array<{ id: string; title?: string; name?: string }> }>(
      "/v1/app/file-projects",
      signal,
    )
  ).items.map((p) => ({ id: p.id, title: p.title || p.name || p.id }));
export const fileBrowser = createFileBrowserAdapter({
  id: "presentation-workshop",
  request: requestApi,
  projects,
  projectFiles: {
    async browse(projectId, signal): Promise<FileBrowserPage> {
      const project = await read<{ document: Deck }>(
        `/v1/presentation-workshop/projects/${encodeURIComponent(projectId)}`,
        signal,
      );
      return {
        items: await referencedBrowserFileIds(
          requestApi,
          presentationAssetIds(project.document),
          projectId,
          signal,
        ),
        breadcrumbs: [],
      };
    },
  },
});
