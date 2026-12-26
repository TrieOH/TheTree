import { Predicate, Schema } from "effect";
import {
  openBffSession,
  type BffHandlerConfig,
} from "@trieoh/front-core/auth/bff/handler";
import { privateJsonResponse } from "@/shared/lib/http-cache";
import { bffConfig } from "./bff-handler";
import {
  accountRequest,
  createdKey,
  identifier,
  keyFields,
} from "../lib/account-security";

const isAccountRequest = Schema.is(accountRequest);
const isIdentifier = Schema.is(identifier);
const decodeCreatedKey = Schema.decodeUnknownSync(createdKey);
const decodeProjectKeys = Schema.decodeUnknownSync(
  Schema.Struct({
    items: Schema.NullOr(
      Schema.Array(Schema.Struct({ ...keyFields, subject_id: identifier })),
    ),
  }),
);

function projectKeys(
  config: BffHandlerConfig,
  project: string,
  secret: string,
) {
  const base = config.identityX.baseURL.replace(/\/+$/, "");
  const url = `${base}/projects/${project}/api_keys`;
  const binding = config.bindings?.identityX;
  const headers = { "X-API-Key": secret, "Content-Type": "application/json" };

  function send(suffix: string, method: string, body?: object) {
    const init = {
      method,
      redirect: "error" as const,
      headers,
      body: body ? JSON.stringify(body) : undefined,
    };
    return binding ? binding.fetch(url + suffix, init) : fetch(url + suffix, init);
  }

  return {
    list: (subject: string) => send("?subject_id=" + subject, "GET"),
    create: (subject: string, name: string) =>
      send("", "POST", { subject_id: subject, name, env: "production" }),
    revoke: (id: string) => send("/" + id, "DELETE"),
  };
}

export async function handleSecurity(
  request: Request,
  env: Env,
  ctx?: ExecutionContext,
) {
  if (
    request.headers.get("Origin") !== new URL(request.url).origin ||
    request.headers.get("Content-Type")?.split(";")[0] !== "application/json"
  )
    return privateJsonResponse({}, { status: 403 });
  const input = await request.json<unknown>().catch(() => null);
  if (!isAccountRequest(input) || Predicate.hasProperty(input, "target"))
    return privateJsonResponse({}, { status: 400 });

  const config = bffConfig(env, ctx);
  const { bff, cookie } = await openBffSession(request, config);
  const reply = (status: number, data: unknown = {}) =>
    cookie.applyTo(privateJsonResponse(data, { status }));

  try {
    if (input.action === "password") {
      const { current_password, new_password, revoke_api_keys } = input;
      const result = await bff.request({
        target: "identityx",
        method: "POST",
        path: "/auth/change-password",
        body: {
          current_password,
          new_password,
          revoke_api_keys: revoke_api_keys === true,
        },
      });
      return reply(result.success ? 200 : result.code);
    }

    const project = env.VITE_TRIEOH_AUTH_PROJECT_ID;
    const secret = env.IDENTITYX_ACCESS_API_KEY;
    if (!project || !secret) return reply(503);
    const identity = await bff.introspect();
    const user = identity.data?.subject;
    if (
      !identity.success ||
      identity.data?.cred?.type !== "token" ||
      user?.type !== "human" ||
      user.project_id !== project ||
      !isIdentifier(user.id)
    )
      return reply(401);

    const keys = projectKeys(config, project, secret);
    if (input.action === "create") {
      const result = await keys.create(user.id, input.name.trim());
      if (!result.ok) return reply(result.status);
      return reply(200, decodeCreatedKey(await result.json()));
    }

    // The service can delete any user key in this project. Verify ownership first.
    const result = await keys.list(user.id);
    if (!result.ok) return reply(result.status);
    const { items } = decodeProjectKeys(await result.json());
    const owned = (items ?? []).filter((key) => key.subject_id === user.id);
    if (input.action === "revoke") {
      if (!owned.some((key) => key.id === input.id)) return reply(404);
      const revoked = await keys.revoke(input.id);
      return reply(revoked.ok ? 200 : revoked.status);
    }
    return reply(200, {
      items: owned.map(({ subject_id: _subject, ...key }) => key),
    });
  } catch {
    return reply(502);
  }
}
