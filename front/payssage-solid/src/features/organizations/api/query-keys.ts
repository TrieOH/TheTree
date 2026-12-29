/**
 * The names are of IdentityX, and `ts` only generates Payssage's queries here.
 * With who is in the team in it, they are asked for again when that changes.
 */
export const peopleKey = (org: string, memberIds: readonly string[]) =>
  ["identityx", "people", org, ...memberIds.toSorted()] as const;
