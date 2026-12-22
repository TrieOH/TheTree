import type { PostHogConfig } from "@trieoh/front-core-solid";

function stripUrlParameters(properties: Record<string, unknown> | undefined) {
  if (!properties) return;

  for (const [key, value] of Object.entries(properties)) {
    if (typeof value === "string" && /url|referrer/i.test(key)) {
      properties[key] = value.split(/[?#]/, 1)[0];
    }
  }
}

const key = import.meta.env.VITE_POSTHOG_KEY?.trim();

export const postHogConfig: PostHogConfig = {
  key: key && key !== "phc_" ? key : "",
  host: import.meta.env.VITE_POSTHOG_HOST,
  options: {
    autocapture: false,
    disable_session_recording: true,
    save_campaign_params: false,
    before_send: (event) => {
      if (!event) return null;
      // Authentication links can carry tokens or OAuth codes in the URL.
      stripUrlParameters(event.properties);
      stripUrlParameters(event.$set);
      stripUrlParameters(event.$set_once);
      return event;
    },
  },
};
