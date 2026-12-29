import { Schema } from "@trieoh/front-core-solid/effect-schema";
import type {
  HardCreateIntentRequest,
  IntentStatus,
  Seller,
  Wallet,
} from "@trieoh/payssage-api/schemas";
import { Option } from "effect";
import { readMoney } from "@/features/transactions/model/transactions";

/** The payment as it is typed. */
export interface SimulationForm {
  sellerId: string;
  /** Like "120,50". */
  amount: string;
  status: IntentStatus;
  order: string;
  group: string;
  /** JSON, or nothing. */
  metadata: string;
}

const jsonObject = Schema.decodeUnknownOption(
  Schema.fromJsonString(Schema.JsonObject),
);
/** The app's own data for a payment. Nothing when the text isn't an object. */
export const readMetadata = (text: string) =>
  text.trim() ? Option.getOrUndefined(jsonObject(text)) : {};

/** What to send, on the side the wallet is on. Nothing while something is missing. */
export function simulation(
  wallet: Pick<Wallet, "id" | "sandbox">,
  sellers: readonly Pick<Seller, "id" | "provider">[],
  form: SimulationForm,
): HardCreateIntentRequest | undefined {
  const seller = sellers.find((item) => item.id === form.sellerId);
  const cents = readMoney(form.amount);
  const metadata = readMetadata(form.metadata);
  if (!seller || !cents || !metadata) return undefined;
  const group = form.group.trim();
  return {
    wallet_id: wallet.id,
    seller_id: seller.id,
    provider: seller.provider,
    provider_data: {},
    amount_cents: cents,
    currency: "BRL",
    sandbox: wallet.sandbox,
    status: form.status,
    external_id: form.order.trim() || undefined,
    group: group ? { id: group } : undefined,
    metadata: Object.keys(metadata).length ? metadata : undefined,
  };
}

export const simulationProblems = {
  "test-mode-only":
    "O servidor do Payssage não está em Test Mode, então não dá para simular.",
  "invalid-metadata": "O metadata não foi aceito. Confira o JSON.",
  "intent-status": "Só um pagamento aprovado pode ser devolvido.",
};
