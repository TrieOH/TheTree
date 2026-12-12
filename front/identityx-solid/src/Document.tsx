import { HydrationScript } from "@solidjs/web";
import type { ParentProps } from "solid-js";
import geist from "./features/home/geist.woff2?url";
import space from "./features/home/space-grotesk.woff2?url";

export default function Document(props: ParentProps) {
  return (
    <html lang="en" class="overlay-scrollbar">
      <head>
        <meta charset="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <meta
          name="description"
          content="Build sign-in with IdentityX. Manage accounts, sessions, OAuth and API keys in one place."
        />
        <meta name="color-scheme" content="light dark" />
        <script>{`(() => {
          let theme;
          try { theme = localStorage.getItem("identityx-theme"); } catch {}
          if (theme !== "light" && theme !== "dark")
            theme = matchMedia("(prefers-color-scheme: light)").matches ? "light" : "dark";
          document.documentElement.dataset.theme = theme;
        })();`}</script>
        <link rel="icon" href="/favicon.ico" sizes="any" />
        <link rel="icon" href="/favicon.svg" type="image/svg+xml" />
        <link
          rel="preload"
          as="font"
          type="font/woff2"
          href={space}
          crossorigin="anonymous"
        />
        <link
          rel="preload"
          as="font"
          type="font/woff2"
          href={geist}
          crossorigin="anonymous"
        />
        <title>IdentityX — Authentication for developers</title>
        <HydrationScript />
      </head>
      <body class="min-w-[320px] bg-background font-body text-foreground antialiased">
        <a
          href="#main-content"
          class="sr-only focus:not-sr-only focus:fixed focus:top-4 focus:left-4 focus:z-10 focus:rounded-md focus:bg-card focus:p-3"
        >
          Skip to content
        </a>
        {props.children}
      </body>
    </html>
  );
}
