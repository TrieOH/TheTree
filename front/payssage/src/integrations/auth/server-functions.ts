import { env as worker } from "cloudflare:workers";
import { createServerFn } from "@tanstack/react-start";
import { createTanStackIdentityXBff } from "@trieoh/front-core-react/server";
import * as z from "zod";
import { env } from "@/env";

const bff = createTanStackIdentityXBff({
  identityX: {
    baseURL: env.VITE_AUTH_API_URL,
    projectId: env.VITE_TRIEOH_AUTH_PROJECT_ID,
  },
  session: {
    password: env.AUTH_SESSION_PASSWORD,
    name: "payssage-auth",
    secure: import.meta.env.PROD,
  },
  apiBaseURL: env.VITE_API_URL,
  // `vite dev` has no API Workers to bind to: it calls the VITE_* URLs.
  bindings: import.meta.env.DEV
    ? undefined
    : { identityX: worker.IDENTITYX_API, api: worker.PAYSSAGE_API },
});

export const loginServerFn = createServerFn({ method: "POST" })
  .validator(z.object({ email: z.email(), password: z.string().min(1) }))
  .handler(({ data }) => bff.login(data.email, data.password));

const passwordInput = z.object({
  password: z.string().min(1),
  documents: z
    .array(
      z.object({
        document: z.string(),
        version: z.string(),
        accepted: z.boolean(),
        language: z.string().optional(),
      }),
    )
    .optional(),
});
export const setPasswordServerFn = createServerFn({ method: "POST" })
  .validator(passwordInput)
  .handler(({ data }) => bff.setPassword(data.password, data.documents));

export const registerServerFn = createServerFn({ method: "POST" })
  .validator(passwordInput.extend({ email: z.email() }))
  .handler(({ data }) =>
    bff.register(data.email, data.password, data.documents),
  );

export const logoutServerFn = createServerFn({ method: "POST" }).handler(() =>
  bff.logout(),
);

export const refreshServerFn = createServerFn({ method: "POST" }).handler(() =>
  bff.refresh(),
);

export const restoreSessionServerFn = createServerFn({ method: "GET" }).handler(
  () => bff.restore(),
);

export const authenticatedProxyServerFn = createServerFn({ method: "POST" })
  .validator(
    z.object({
      target: z.enum(["identityx", "api"]).optional(),
      dataAccessToken: z.string().min(1).optional(),
      path: z
        .string()
        .startsWith("/")
        .refine((path) => !path.startsWith("//")),
      method: z.enum(["GET", "POST", "PUT", "PATCH", "DELETE"]).optional(),
      body: z.json().optional(),
      headers: z.record(z.string(), z.string()).optional(),
    }),
  )
  .handler(({ data }) => bff.request(data));
