import { createFileBrowserAdapter } from "@fpl/core-ui/files";
import { requestApi } from "@platform/api/client";

export const fileBrowser = createFileBrowserAdapter({
  id: "presentation-workshop",
  request: requestApi,
  projectFiles: "references",
});
