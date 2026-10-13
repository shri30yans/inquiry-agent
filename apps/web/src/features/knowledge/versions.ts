import type { KnowledgeItem } from "./api";

export interface VersionContext {
  /** The version this item was created from. */
  previous: KnowledgeItem | undefined;
  /** A version created from this item; at most one can exist. */
  next: KnowledgeItem | undefined;
  /** The currently published version of the same fact, when it is not this item. */
  published: KnowledgeItem | undefined;
}

export function versionContext(items: KnowledgeItem[], item: KnowledgeItem): VersionContext {
  return {
    previous: item.supersedes_id ? items.find((candidate) => candidate.id === item.supersedes_id) : undefined,
    next: items.find((candidate) => candidate.supersedes_id === item.id),
    published: items.find((candidate) => candidate.series_id === item.series_id && candidate.status === "published" && candidate.id !== item.id),
  };
}

/** A new version can be started from a published or archived item that has not been versioned yet. */
export function canStartVersion(item: KnowledgeItem, context: VersionContext): boolean {
  return item.status !== "draft" && !context.next;
}
