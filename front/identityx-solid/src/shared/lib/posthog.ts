import type { PostHogConfig } from "@trieoh/front-core-solid";
import type { PostHogConfig as SDKConfig } from "posthog-js";

const key = import.meta.env.VITE_POSTHOG_KEY?.trim();

/** Clicks, but never what a button says or links to: it can hold a name. */
export const clickCapture = {
  autocapture: {
    dom_event_allowlist: ["click"],
    capture_copied_text: false,
    element_attribute_ignorelist: [
      "alt",
      "aria-description",
      "aria-label",
      "href",
      "name",
      "placeholder",
      "src",
      "title",
      "value",
    ],
  },
  mask_all_text: true,
} satisfies Partial<SDKConfig>;

let clicks = false;

// The shared provider starts PostHog, after login, with clicks off. Its first
// event means it is running, so that is when IdentityX turns them on.
function recordClicks() {
  if (clicks) return;
  clicks = true;
  void import("posthog-js").then(({ default: posthog }) =>
    posthog.set_config(clickCapture),
  );
}

export const postHogConfig: PostHogConfig = {
  key: key && key !== "phc_" ? key : "",
  host: import.meta.env.VITE_POSTHOG_HOST,
  options: {
    before_send: (event) => {
      recordClicks();
      return event;
    },
  },
};
