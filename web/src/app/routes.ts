export type StudioPage =
  | "thought-workshop-community"
  | "thought-workshop-favorites"
  | "thought-workshop-published"
  | "home"
  | "creative-workshop"
  | "creative-workshop-mine"
  | "creative-workshop-new"
  | "creative-workshop-editor"
  | "creative-workshop-detail"
  | "apps"
  | "cloud-control"
  | "amadeus"
  | "files"
  | "tools"
  | "integrations-tool-apis"
  | "integrations-mcp"
  | "integrations-skills"
  | "integrations-external-connections"
  | "video-frame-exporter"
  | "video-downloader"
  | "model-test"
  | "code-agents"
  | "model-service"
  | "model-call-logs";

export type WorkshopPage =
  | "spreadsheet-workshop-projects"
  | "spreadsheet-workshop-editor"
  | "interview-assistant-session"
  | "presentation-workshop-projects"
  | "presentation-workshop-templates"
  | "presentation-workshop-template-editor"
  | "presentation-workshop-editor"
  | "thought-workshop-notes"
  | "thought-workshop-editor"
  | "thought-workshop-legacy"
  | "thought-workshop-official"
  | "visual-workshop-projects"
  | "visual-workshop-canvas"
  | "visual-workshop-assets"
  | "visual-workshop-card-library"
  | "visual-workshop-tasks"
  | "galgame-workshop-projects"
  | "galgame-workshop-overview"
  | "galgame-workshop-editor"
  | "galgame-workshop-preview"
  | "video-editor-projects"
  | "video-editor-editor"
  | "video-editor-tasks"
  | "motion-compositor-projects"
  | "motion-compositor-editor"
  | "audio-annotation-projects"
  | "audio-annotation-editor"
  | "director-desk-projects"
  | "director-desk-editor";

export type VisualWorkshopPage = Extract<
  WorkshopPage,
  `visual-workshop-${string}`
>;
export type GalgameWorkshopPage = Extract<
  WorkshopPage,
  `galgame-workshop-${string}`
>;
export type VideoEditorPage = Extract<WorkshopPage, `video-editor-${string}`>;
export type AudioAnnotationPage = Extract<
  WorkshopPage,
  `audio-annotation-${string}`
>;
export type DirectorDeskPage = Extract<WorkshopPage, `director-desk-${string}`>;

export type AppPage = StudioPage | WorkshopPage;

export type AppRoute = {
  search?: string;
  page: AppPage;
  projectId?: string;
  documentId?: string;
};
