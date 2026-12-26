import type { ActorProfile } from "@trieoh/identityx-api/schemas";

import { profileText } from "./fields";
import { profileKeys } from "./query-keys";

export { profileKeys };
export { actorProfilesQueryOptions } from "./batch";

export function profileDisplayName(
  profile?: ActorProfile | null,
): string | undefined {
  const handle = profile?.handle?.trim();
  const name = profile?.profile?.display_name ?? profile?.profile?.name;
  return handle ? "@" + handle : profileText(name) || undefined;
}
