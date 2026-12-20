export const accountKeys = {
  all: ["account"] as const,
  linkedIdentities: (actorId?: string) =>
    ["linked-identities", actorId] as const,
};
