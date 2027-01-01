import { getDraft, saveDraft } from "@trieoh/informd-api";
import type { Draft, SaveDraftRequest } from "@trieoh/informd-api/schemas";
import { orvalData } from "@trieoh/api-client";

export const readDraft = (form: string) =>
  getDraft(form).then(orvalData<Draft>);

export async function changeDraft(
  form: string,
  edit: (draft: SaveDraftRequest) => void,
) {
  const draft: SaveDraftRequest = await readDraft(form);
  edit(draft);
  return saveDraft(form, draft).then(orvalData<Draft>);
}

export function draftPage(draft: SaveDraftRequest, id: string) {
  const page = draft.pages.find((item) => item.id === id);
  if (!page) throw new Error("Page no longer exists. Reload the form.");
  return page;
}
