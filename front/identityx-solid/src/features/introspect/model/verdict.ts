import { isNumber } from "effect/Predicate";
import { formatTimestamp } from "@/features/domains/model";
import type { DecodedToken } from "./credential";
import type { SignatureCheck } from "./signature";

export interface Verdict {
  tone: "success" | "warning" | "destructive" | "muted";
  title: string;
  detail: string;
}

const UNITS = [
  ["day", 86_400],
  ["hour", 3_600],
  ["minute", 60],
  ["second", 1],
] as const;

/** "in 12 minutes", "3 days ago". */
export function fromNow(seconds: number, now: number): string {
  const left = Math.round(seconds - now / 1000);
  const [unit, size] =
    UNITS.find(([, length]) => Math.abs(left) >= length) ?? UNITS[3];
  return new Intl.RelativeTimeFormat("en", { numeric: "auto" }).format(
    Math.trunc(left / size),
    unit,
  );
}

function when(seconds: number) {
  return formatTimestamp(new Date(seconds * 1000).toString()) ?? "an unknown date";
}

export function tokenVerdict(
  token: DecodedToken,
  check: SignatureCheck,
  now: number,
): Verdict {
  switch (check) {
    case "foreign":
      return {
        tone: "destructive",
        title: "Not an IdentityX token",
        detail:
          "It can be read, but it isn't signed the way IdentityX signs its tokens.",
      };
    case "unknown-key":
      return {
        tone: "destructive",
        title: "Unknown signing key",
        detail:
          "IdentityX has no public key with this ID. The token came from somewhere else, or its key was retired.",
      };
    case "invalid":
      return {
        tone: "destructive",
        title: "Invalid signature",
        detail: "The token was changed after it was signed. Don't trust it.",
      };
    case "unsupported":
      return {
        tone: "muted",
        title: "Signature not checked",
        detail:
          "This browser can't check it. Update it, or open this page over HTTPS.",
      };
    case "valid":
      return signedTokenVerdict(token.payload, now);
  }
}

function signedTokenVerdict({ exp, nbf }: DecodedToken["payload"], now: number): Verdict {
  const hasExpiry = isNumber(exp);
  if (hasExpiry && exp * 1000 <= now)
    return {
      tone: "warning",
      title: "Expired",
      detail: `The signature is genuine, but the token expired ${fromNow(exp, now)}.`,
    };
  if (isNumber(nbf) && nbf * 1000 > now)
    return {
      tone: "warning",
      title: "Not active yet",
      detail: `The signature is genuine, but the token only works from ${when(nbf)}.`,
    };
  return {
    tone: "success",
    title: "Valid signature",
    detail:
      hasExpiry
        ? `Signed by IdentityX. Expires ${fromNow(exp, now)}, unless its session ends first.`
        : "Signed by IdentityX.",
  };
}
