/** The profile is of IdentityX, and `ts` only generates Payssage's queries here. */
export const profileKey = (actorId: string) =>
  ["identityx", "profile", actorId] as const;
