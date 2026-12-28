import { createSignal, onSettled } from "solid-js";
import { Button } from "@trieoh/ui-solid";
import { CoinBackground } from "./CoinBackground";
import Play from "~icons/lucide/play";
import Pause from "~icons/lucide/pause";
export function Hero(props: { light: boolean }) {
  const reduced = matchMedia("(prefers-reduced-motion: reduce)");
  const [paused, setPaused] = createSignal(reduced.matches, { name: "paused" });
  onSettled(() => {
    const sync = () => setPaused(reduced.matches);
    reduced.addEventListener("change", sync);
    return () => reduced.removeEventListener("change", sync);
  });
  return (
    <>
      <CoinBackground light={props.light} paused={paused()} />
      <section class="relative flex min-h-hero flex-col justify-center py-7">
        <h1 class="font-heading text-hero text-shadow-lg text-shadow-background">
          O que você quer
          <br />
          <span class="text-ink">
            integrar?
            <span class="ml-[.14em] inline-block h-[.72em] w-[.36em] bg-accent" />
          </span>
        </h1>
        <p class="mt-4 max-w-3/5 text-sm leading-snug text-muted-foreground text-shadow-md text-shadow-background md:mt-5 md:text-base lg:text-lg">
          Explore a API com comandos cURL e exemplos de resposta.
        </p>
        <Button
          size="icon"
          variant="outline"
          shape="pill"
          class="absolute right-0 bottom-4 bg-background/95 md:bottom-6"
          aria-label={paused() ? "Retomar animação" : "Pausar animação"}
          onClick={() => setPaused((v) => !v)}
        >
          {paused() ? <Play /> : <Pause />}
        </Button>
      </section>
    </>
  );
}
