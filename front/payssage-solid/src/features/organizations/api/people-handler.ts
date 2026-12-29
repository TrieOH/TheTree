import type { openBffSession } from "@trieoh/front-core/auth/bff/handler";
import type { Account } from "../model/people";

type Session = Awaited<ReturnType<typeof openBffSession>>;
interface Config {
  /** Where IdentityX is, and the key of a service of the project. */
  identityX: { baseURL: string; projectId: string; apiKey: string };
  /** The private entrance of IdentityX, in production. */
  binding?: { fetch(url: string, init: RequestInit): Promise<Response> };
}

const uuid = /^[\da-f]{8}(-[\da-f]{4}){3}-[\da-f]{12}$/i;
/** The most IdentityX takes at once. */
const BATCH = 200;

const answer = (status: number, body: object = {}) =>
  Response.json(body, { status, headers: { "Cache-Control": "no-store" } });
const text = (value: unknown) =>
  (typeof value === "string" && value.trim()) || undefined;

/**
 * Who is in an organization, with the names, e-mails and photos of IdentityX.
 *
 * IdentityX only shows a private profile to a service of the project, so this
 * asks with a key. It never takes the IDs from the browser: they are of the
 * members Payssage gives to the person who is asking, and to nobody else.
 */
export async function answerPeople(
  request: Request,
  { bff, cookie }: Session,
  { identityX, binding }: Config,
): Promise<Response> {
  const reply = (status: number, body?: object) =>
    cookie.applyTo(answer(status, body));
  const input = (await request.json().catch(() => null)) as {
    organization_id?: unknown;
  } | null;
  const org = input?.organization_id;
  if (typeof org !== "string" || !uuid.test(org)) return reply(400);

  const team = await bff.request({
    path: `/organizations/${org}/members`,
    method: "GET",
  });
  if (!team.success) return reply(team.code >= 400 ? team.code : 502);
  const members = (team.data as { items?: { member_id: string }[] }).items;
  const ids = (members ?? []).map((member) => member.member_id);

  const ip = request.headers.get("CF-Connecting-IP");
  async function batch<T>(kind: "actors" | "profiles", actor_ids: string[]) {
    const url = `${identityX.baseURL.replace(/\/+$/, "")}/projects/${identityX.projectId}/${kind}:batch`;
    const init = {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        "X-API-Key": identityX.apiKey,
        ...(binding && ip && { "X-Client-IP": ip }),
      },
      body: JSON.stringify({ actor_ids }),
      signal: AbortSignal.timeout(10_000),
    };
    const response = await (binding
      ? binding.fetch(url, init)
      : fetch(url, init));
    if (!response.ok) throw new Error(`${kind} answered ${response.status}`);
    return ((await response.json()) as { items: T[] }).items;
  }
  const accountsOf = async (some: string[]): Promise<Account[]> => {
    const [actors, profiles] = await Promise.all([
      batch<{ id: string; email?: string | null }>("actors", some),
      batch<{
        actor_id: string;
        handle?: string | null;
        pfp_url?: string | null;
        profile?: { display_name?: unknown } | null;
      }>("profiles", some),
    ]);
    const emails = new Map(actors.map(({ id, email }) => [id, email]));
    const profileOf = new Map(profiles.map((item) => [item.actor_id, item]));
    return some.map((id) => {
      const profile = profileOf.get(id);
      return {
        id,
        name: text(profile?.profile?.display_name) ?? text(profile?.handle),
        email: text(emails.get(id)),
        photo: text(profile?.pfp_url),
      };
    });
  };
  try {
    const parts = Array.from(
      { length: Math.ceil(ids.length / BATCH) },
      (_, part) => ids.slice(part * BATCH, (part + 1) * BATCH),
    );
    return reply(200, {
      items: (await Promise.all(parts.map(accountsOf))).flat(),
    });
  } catch (error) {
    console.error("[people] IdentityX didn't answer", error);
    return reply(502);
  }
}
