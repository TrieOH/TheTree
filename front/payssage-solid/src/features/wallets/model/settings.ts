import {
  createSchema,
  getFieldErrors,
  max,
  maxLength,
  min,
  minLength,
  pattern,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";
import {
  WalletNotify,
  type UpdateWalletSettingsRequest,
  type Wallet,
} from "@trieoh/payssage-api/schemas";
import { SchemaTransformation } from "effect";
import { changesTo } from "@/shared/lib/changes";

const feeText = (bps: number) =>
  (bps / 100).toLocaleString("pt-BR", { useGrouping: false });
const feeHelp = { message: "Use um número de 0 a 100, como 2,5." };
/** "2,5" is 250 basis points. */
const fee = Schema.Trim.pipe(
  pattern(/^\d{1,3}([.,]\d{1,2})?$/, feeHelp),
  Schema.decodeTo(
    Schema.Number,
    SchemaTransformation.transform({
      decode: (text) => Math.round(Number(text.replace(",", ".")) * 100),
      encode: feeText,
    }),
  ),
  max(10_000, feeHelp),
);
const whole = (least: number, most: number, message: string) =>
  Schema.Trim.pipe(
    pattern(/^\d+$/, { message }),
    Schema.decodeTo(Schema.FiniteFromString),
    min(least, { message }),
    max(most, { message }),
  );
const nameHelp = { message: "Use de 1 a 100 letras." };
const settings = createSchema(
  Schema.Struct({
    name: Schema.Trim.pipe(minLength(1, nameHelp), maxLength(100, nameHelp)),
    fee,
    deadline: whole(0, 43_200, "Use de 0 a 43.200 minutos (30 dias)."),
    attempts: whole(1, 15, "Use de 1 a 15."),
    refunds: Schema.Boolean,
    donations: Schema.Boolean,
    notify: Schema.Literals(Object.values(WalletNotify)),
  }),
);

/** The settings as they are typed. */
export interface SettingsForm {
  name: string;
  /** In percent, like "2,5". */
  fee: string;
  /** In minutes. "0" is no deadline. */
  deadline: string;
  attempts: string;
  refunds: boolean;
  donations: boolean;
  notify: Wallet["notify"];
}
export const settingsForm = (wallet: Wallet): SettingsForm => ({
  name: wallet.name,
  fee: feeText(wallet.fee_bps),
  deadline: String(wallet.default_deadline_minutes ?? 0),
  attempts: String(wallet.card_attempt_limit),
  refunds: wallet.refunds_allowed,
  donations: wallet.donations_allowed,
  notify: wallet.notify,
});

const saved = (wallet: Wallet) => ({
  name: wallet.name,
  fee_bps: wallet.fee_bps,
  default_deadline_minutes: wallet.default_deadline_minutes ?? 0,
  card_attempt_limit: wallet.card_attempt_limit,
  refunds_allowed: wallet.refunds_allowed,
  donations_allowed: wallet.donations_allowed,
  notify: wallet.notify,
});

/** What to send: only what changed. Or what is wrong with each field. */
export function readSettings(
  wallet: Wallet,
  form: SettingsForm,
): {
  changes?: UpdateWalletSettingsRequest;
  /** What is typed isn't what is saved, even while it can't be sent. */
  changed: boolean;
  errors: Partial<Record<keyof SettingsForm, string>>;
} {
  const read = settings.safeParse(form);
  if (!read.success)
    return { changed: true, errors: getFieldErrors<SettingsForm>(read) };
  const { data } = read;
  const changes = changesTo(saved(wallet), {
    name: data.name,
    fee_bps: data.fee,
    default_deadline_minutes: data.deadline,
    card_attempt_limit: data.attempts,
    refunds_allowed: data.refunds,
    donations_allowed: data.donations,
    notify: data.notify,
  });
  return { changes, changed: changes !== undefined, errors: {} };
}
