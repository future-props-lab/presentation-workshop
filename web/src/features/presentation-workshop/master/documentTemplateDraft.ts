import type { Deck } from "../types";
import { newId } from "../templates";
import type { Change } from "./model";

/** Initial local draft only; applying a template still uses the existing preview/CAS flow. */
export function initialTemplateChapters(deck: Deck, makeId = newId) {
  return deck.chapters?.length ? deck.chapters : [
    ...new Set(deck.slides.map((s) => s.section).filter((s): s is string => !!s)),
  ].map((title) => ({ id: makeId(), title }));
}

export function initialTemplateMappings(
  slides: Deck["slides"], chapters: NonNullable<Deck["chapters"]>,
): NonNullable<Change["mappings"]> {
  return slides.map((s) => ({
    slide_id: s.id,
    title: s.title ?? "",
    page_type: s.page_type ?? "content",
    chapter_id: s.chapter_id ?? chapters.find((c) => c.title === s.section)?.id ?? null,
    title_element_ids: [],
  }));
}
