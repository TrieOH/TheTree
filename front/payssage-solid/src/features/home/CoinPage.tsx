import { Link } from "@tanstack/solid-router";
import { Button, buttonVariants } from "@trieoh/ui-solid";
import { Show, type ParentProps } from "solid-js";
import ArrowLeft from "~icons/lucide/arrow-left";
import Pause from "~icons/lucide/pause";
import Play from "~icons/lucide/play";
import { useTheme } from "@/shared/lib/theme";
import { useCoinMotion } from "@/shared/lib/use-coin-motion";
import { Brand, ThemeToggle } from "@/shared/ui/Brand";
import { CoinBackground } from "./CoinBackground";

/** A page of its own with one thing to do, beside the coin. */
export function CoinPage(
  props: ParentProps<{
    /** Has a way back to the home page at the top. */
    back?: boolean;
  }>,
) {
  const theme = useTheme();
  const motion = useCoinMotion();
  return (
    <main
      id="main-content"
      tabindex={-1}
      class="relative isolate flex min-h-dvh flex-col"
    >
      <div class="pointer-events-none fixed inset-0 -z-10 opacity-10 md:opacity-40 md:mask-l-from-25% md:mask-l-to-53%">
        <CoinBackground light={theme.light()} paused={motion.paused()} />
      </div>
      <header class="container mx-auto flex items-center justify-between px-5 py-5 sm:px-8 xl:max-w-6xl">
        <Show when={props.back}>
          <Link to="/" class={buttonVariants({ variant: "ghost", size: "sm" })}>
            <ArrowLeft class="size-4" /> Voltar
          </Link>
        </Show>
        <div class="ml-auto flex gap-2">
          <Button
            size="icon"
            variant="ghost"
            aria-label={
              motion.paused() ? "Retomar animação" : "Pausar animação"
            }
            onClick={motion.toggle}
          >
            {motion.paused() ? <Play /> : <Pause />}
          </Button>
          <ThemeToggle light={theme.light()} toggle={theme.toggle} />
        </div>
      </header>
      <div class="mx-auto w-full max-w-md px-5 pt-[6vh] pb-16 md:ml-[max(4vw,calc(50%-32rem))] md:mr-0 md:pt-[12vh]">
        <div class="mb-8 flex justify-center">
          <Brand />
        </div>
        {props.children}
      </div>
    </main>
  );
}
