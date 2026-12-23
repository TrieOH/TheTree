import type { ServiceId } from "./services";

// What the products need from each other, for the map. A line is drawn from
// the one that needs something to the one that gives it.

export interface Need {
  from: ServiceId;
  to: ServiceId;
  /** The word beside the line. */
  what: string;
  /** What happens over it, in a sentence. */
  says: string;
}

const signIn = (from: ServiceId, name: string): Need => ({
  from,
  to: "identityx",
  what: "sign-in",
  says: `People sign in to ${name} with their IdentityX account.`,
});

export const NEEDS: readonly Need[] = [
  { from: "univents", to: "payssage", what: "payments", says: "When someone buys a ticket, Univents asks Payssage to charge them." },
  signIn("univents", "Univents"),
  signIn("payssage", "Payssage"),
  signIn("informd", "Informd"),
];

/** WSPR's line goes around everyone, so it is one need and not one per service. */
export const SECRETS = {
  to: "wspr" as ServiceId,
  what: "secrets",
  title: "Everyone to WSPR",
  says: "Each service asks WSPR for its passwords and keys when it starts. Informd already does, and the others move soon.",
};

/** The services on the other end of one service's lines, itself included. */
export function connectedTo(id: ServiceId, all: readonly ServiceId[]): Set<ServiceId> {
  if (id === SECRETS.to) return new Set(all);
  return new Set([id, SECRETS.to, ...NEEDS.filter((n) => n.from === id || n.to === id).flatMap((n) => [n.from, n.to])]);
}
