import { getProfileByHandle } from "@trieoh/identityx-api";
import type { ProjectMember } from "@trieoh/identityx-api/schemas";
import { Effect } from "effect";

const UUID_RE =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function resolveTargetActor(
  raw: string,
  members?: readonly ProjectMember[],
): Promise<string | undefined> {
  return Effect.runPromise(
    Effect.gen(function* () {
      const input = raw.trim();
      if (!input) return undefined;
      if (UUID_RE.test(input)) return input;

      const normalized = input.replace(/^@/, "").toLowerCase();
      const member = members?.find(
        (member) =>
          member.handle?.toLowerCase() === normalized ||
          member.email?.toLowerCase() === normalized,
      );
      if (member) return member.actor_id;
      if (!input.startsWith("@") && input.includes("@")) return undefined;

      return yield* Effect.tryPromise((signal) =>
        getProfileByHandle(normalized, undefined, { signal }),
      ).pipe(
        Effect.map((response) =>
          response.status === 200 ? response.data.actor_id || undefined : undefined,
        ),
        Effect.orElseSucceed(() => undefined),
      );
    }),
  );
}
