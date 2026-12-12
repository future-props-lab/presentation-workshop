import { Presentation } from "lucide-react";
import type { components } from "@generated/api";

export const PRESENTATION_WORKSHOP_DEFINITION = {
  id: "presentation-workshop",
  serviceId: "presentation" satisfies components["schemas"]["ServiceId"],
  name: "演示工坊",
  category: "productivity",
  description: "用文字、图片和图形整理想法，编辑、放映并导出可编辑 PPTX。",
  capabilities: ["演示文稿", "排版", "PPTX导出"],
  path: "/apps/presentation-workshop",
  icon: Presentation,
  brandImage: "/brand/presentation-workshop-mark.png",
} as const;

export type ApplicationDefinition = typeof PRESENTATION_WORKSHOP_DEFINITION;

// Conversation groups only display a workshop name and its local mark.
function workshop(id: string, name: string) {
  return { id, name, brandImage: `/brand/${id}-mark.png` };
}

export const APPLICATION_DEFINITIONS = [
  PRESENTATION_WORKSHOP_DEFINITION,
  workshop("thought-workshop", "思绪工坊"),
  workshop("interview-assistant", "面试助手"),
  workshop("visual-workshop", "视觉创作工坊"),
  workshop("galgame-workshop", "Galgame 工坊"),
  workshop("video-editor", "视频剪辑工坊"),
  workshop("motion-compositor", "特效制作工坊"),
  workshop("audio-annotation", "录音标注工坊"),
  workshop("director-desk", "导演台"),
  workshop("spreadsheet-workshop", "表格工坊"),
] as const;
