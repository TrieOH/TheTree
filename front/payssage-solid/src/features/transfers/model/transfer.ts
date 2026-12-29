import type {
  OfferWalletBody,
  Organization,
  Transfer,
} from "@trieoh/payssage-api/schemas";

import { shortId } from "@/shared/lib/text";

/** Who a transfer goes to. The API only has the ID of a person. */
export function receiverText(
  transfer: Pick<Transfer, "to_actor_id" | "to_organization_id">,
  me: string | undefined,
  organizations: readonly Pick<Organization, "id" | "name">[],
) {
  const { to_actor_id: person, to_organization_id: org } = transfer;
  if (org) {
    const name = organizations.find((item) => item.id === org)?.name;
    return name ? `a organização ${name}` : "outra organização";
  }
  if (person && person === me) return "você";
  return person ? `a pessoa ${shortId(person)}` : "alguém da equipe";
}

/** The places a wallet can go to, besides the organizations of the person. */
export const ME = "me";
export const MEMBER = "member";

/** An organization's wallet can also go to a person of it. */
export function walletDestinations(
  current: string | null,
  organizations: readonly Pick<Organization, "id" | "name">[],
) {
  return [
    ...(current ? [{ value: ME, label: "Minha conta pessoal" }] : []),
    ...organizations
      .filter((org) => org.id !== current)
      .map((org) => ({ value: org.id, label: org.name })),
    ...(current ? [{ value: MEMBER, label: "Outra pessoa da equipe" }] : []),
  ];
}
export const offerTo = (
  destination: string,
  personId: string | undefined,
): OfferWalletBody =>
  destination === ME || destination === MEMBER
    ? { member_id: personId }
    : { organization_id: destination };

export const offerProblems = {
  "transfer-pending":
    "Já existe uma oferta esperando resposta. Retire ela antes.",
  "transfer-to-self": "Isso já é de quem você escolheu.",
  "not-org-member": "Essa pessoa não faz parte da organização.",
};
export const answerProblems = {
  "personal-wallet-taken":
    "Você já tem uma carteira pessoal com esse nome. Mude o nome dela antes.",
  "org-wallet-name-taken":
    "A organização já tem uma carteira com esse nome. Mude o nome dela antes.",
  "not-org-member": "Você não faz mais parte da organização.",
  "transfer-pending": "Esta oferta já foi respondida ou venceu.",
  "not-found": "Esta oferta já foi respondida ou venceu.",
};
