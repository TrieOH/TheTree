import { HydrationScript } from "@solidjs/web";
import type { ParentProps } from "solid-js";
import { THEME_BOOTSTRAP } from "@/shared/lib/theme";

const title = import.meta.env.VITE_APP_TITLE ?? "Informd";

export default function Document(props: ParentProps) {
  return (
    <html lang="en">
      <head>
        <meta charset="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <meta name="color-scheme" content="light dark" />
        <meta name="apple-mobile-web-app-title" content={title} />
        <meta name="mobile-web-app-capable" content="yes" />
        <link rel="manifest" href="/site.webmanifest" />
        <link rel="icon" type="image/png" href="/favicon-96x96.png" sizes="96x96" />
        <link rel="icon" href="/favicon.svg" type="image/svg+xml" />
        <link rel="shortcut icon" href="/favicon.ico" />
        <link rel="apple-touch-icon" href="/apple-touch-icon.png" sizes="180x180" />
        <title>{title}</title>
        {/* Applied before first paint: ThemeProvider only runs once the bundle
            has loaded, so without this a dark-mode user sees a light flash. */}
        <script innerHTML={THEME_BOOTSTRAP} />
        <HydrationScript />
      </head>
      <body class="font-body antialiased wrap-anywhere">
        {/* Client-only shell: painted with the HTML + CSS, removed by
            RouterHost (App.tsx) once the first route is on screen. */}
        <div id="boot" class="fixed inset-0 z-200 bg-background" />
        {props.children}
      </body>
    </html>
  );
}
