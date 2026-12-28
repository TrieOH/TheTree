import { createFileRoute, Link, Outlet } from "@tanstack/solid-router";
import { AuthUIProvider } from "@trieoh/identityx-sdk-ts-solid";
import { Button, buttonVariants } from "@trieoh/ui-solid";
import { useCoinMotion } from "@/shared/lib/use-coin-motion";
import Play from "~icons/lucide/play";
import Pause from "~icons/lucide/pause";
import ArrowLeft from "~icons/lucide/arrow-left";
import { useTheme } from "@/shared/lib/theme";
import { Brand, ThemeToggle } from "@/shared/ui/Brand";
import { CoinBackground } from "@/features/home/CoinBackground";

export const Route = createFileRoute("/auth")({ component: AuthLayout });

function AuthLayout() {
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
        <Link to="/" class={buttonVariants({ variant: "ghost", size: "sm" })}>
          <ArrowLeft class="size-4" /> Voltar
        </Link>
        <div class="flex gap-2">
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
        <AuthUIProvider locale="pt-BR">
          <Outlet />
        </AuthUIProvider>
      </div>
    </main>
  );
}
