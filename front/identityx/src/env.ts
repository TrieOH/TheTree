import { createEnv } from "@t3-oss/env-core";
import * as z from "zod";

export const env = createEnv({
  server: {
    SERVER_URL: z.url().optional(),
    AUTH_SESSION_PASSWORD: z.string().min(32),
    // An API key of the API's PLATFORM_PROJECT_ID project. The BFF sends it so
    // the API limits logins per user. Optional: a new IdentityX has no project
    // to make one in. Without it, everyone using this site shares one limit.
    IDENTITYX_ACCESS_API_KEY: z.string().min(1).optional(),
  },

  /**
   * The prefix that client-side variables must have. This is enforced both at
   * a type-level and at runtime.
   */
  clientPrefix: "VITE_",

  client: {
    VITE_APP_TITLE: z.string().min(1).optional(),
    VITE_API_URL: z.url(),
    VITE_PUBLIC_POSTHOG_HOST: z.url(),
    VITE_PUBLIC_POSTHOG_KEY: z.string(),
  },

  /**
   * What object holds the environment variables at runtime. This is usually
   * `process.env` or `import.meta.env`.
   */
  runtimeEnv: {
    ...import.meta.env,
    SERVER_URL: process.env.SERVER_URL,
    AUTH_SESSION_PASSWORD: process.env.AUTH_SESSION_PASSWORD,
    IDENTITYX_ACCESS_API_KEY: process.env.IDENTITYX_ACCESS_API_KEY,
  },

  /**
   * By default, this library will feed the environment variables directly to
   * the Zod validator.
   *
   * This means that if you have an empty string for a value that is supposed
   * to be a number (e.g. `PORT=` in a ".env" file), Zod will incorrectly flag
   * it as a type mismatch violation. Additionally, if you have an empty string
   * for a value that is supposed to be a string with a default value (e.g.
   * `DOMAIN=` in an ".env" file), the default value will never be applied.
   *
   * In order to solve these issues, we recommend that all new projects
   * explicitly specify this option as true.
   */
  emptyStringAsUndefined: true,
});
