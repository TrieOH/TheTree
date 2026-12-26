import type { PostHogConfig } from "@trieoh/front-core-solid";

const key = import.meta.env.VITE_POSTHOG_KEY?.trim();

export const postHogConfig: PostHogConfig = {
  key: key && key !== "phc_" ? key : "",
  host: import.meta.env.VITE_POSTHOG_HOST,
};
