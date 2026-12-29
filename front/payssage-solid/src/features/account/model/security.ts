import {
  createSchema,
  Schema,
  type Infer,
} from "@trieoh/front-core-solid/effect-schema";

/** What IdentityX asks of a new password. */
export const passwordRules = [
  { label: "8 caracteres", met: (text: string) => text.length >= 8 },
  { label: "Uma letra maiúscula", met: (text: string) => /\p{Lu}/u.test(text) },
  { label: "Um número", met: (text: string) => /\p{N}/u.test(text) },
  { label: "Um símbolo", met: (text: string) => /[\p{P}\p{S}]/u.test(text) },
];

export interface PasswordForm {
  current: string;
  next: string;
  again: string;
}
export const canChangePassword = ({ current, next, again }: PasswordForm) =>
  Boolean(current) &&
  passwordRules.every((rule) => rule.met(next)) &&
  next === again;

export const sameEmail = (one: string, other: string) =>
  one.trim().toLowerCase() === other.trim().toLowerCase();

/** What IdentityX answers when one of the two addresses is confirmed. */
export const emailConfirmation = createSchema(
  Schema.Struct({
    completed: Schema.Boolean,
    old_confirmed: Schema.Boolean,
  }),
);
/** The address that still has to be confirmed. */
export const missingAddress = (answer: Infer<typeof emailConfirmation>) =>
  answer.old_confirmed ? "novo" : "atual";
