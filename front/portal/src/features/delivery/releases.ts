import { parseTag } from "./model";

/** `identityx/v0.49.1` → `v0.49.1`, for a run already labelled with its component. */
export const versionOf = (tag: string) => parseTag(tag)?.version ?? tag;
