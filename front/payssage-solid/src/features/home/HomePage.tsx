import { useTheme } from "@/shared/lib/theme";
import { PublicHeader } from "./PublicHeader";
import { Hero } from "./Hero";
import { ApiGuide } from "./ApiGuide";
import { Terminal } from "./Terminal";
import { createExplorer } from "./explorer";
import { routes } from "./operations";

export function HomePage() {
  const theme = useTheme();
  const explorer = createExplorer();
  return (
    <div class="isolate">
      <PublicHeader
        light={theme.light()}
        toggle={theme.toggle}
        examples={() => explorer.open(routes.createPix)}
        webhooks={() => explorer.open(routes.registerWebhook)}
      />
      <main id="main-content" tabindex={-1}>
        <div class="container mx-auto px-5 sm:px-8 xl:max-w-6xl">
          <Hero light={theme.light()} />
        </div>
        <div class="bg-linear-to-b from-transparent to-background/95 to-[8rem]">
          <div class="container mx-auto px-5 sm:px-8 xl:max-w-6xl">
            <Terminal explorer={explorer} />
            <ApiGuide onSelect={explorer.open} />
          </div>
        </div>
      </main>
    </div>
  );
}
