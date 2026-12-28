import { Link } from "@tanstack/solid-router";
import { Button, buttonVariants } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { Brand, ThemeToggle } from "@/shared/ui/Brand";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import Menu from "~icons/lucide/menu";

export function PublicHeader(props: {
  light: boolean;
  toggle: () => void;
  examples: () => void;
  webhooks: () => void;
}) {
  const { isAuthenticated } = useAuth();
  const [menu, setMenu] = createSignal(false, { name: "menu" });
  return (
    <header
      class="relative z-10 border-b border-border bg-background/95"
      onKeyDown={(e) => {
        if (e.key === "Escape") setMenu(false);
      }}
    >
      <div class="container mx-auto flex h-16 items-center justify-between px-5 sm:px-8 md:h-20 xl:max-w-6xl">
        <Brand onClick={() => setMenu(false)} />
        <nav
          onClick={() => setMenu(false)}
          id="navigation"
          data-open={menu() ? "true" : "false"}
          class="absolute inset-x-0 top-full hidden gap-4 bg-card p-5 text-sm shadow-xl max-md:data-[open=true]:grid md:static md:flex md:gap-8 md:bg-transparent md:p-0 md:shadow-none *:py-2 *:text-center *:hover:text-ink"
        >
          <Link to="/" hash="quickstart">
            Quickstart
          </Link>
          <Link to="/" hash="api">
            API
          </Link>
          <Button
            variant="ghost"
            class="h-auto px-0 font-normal hover:bg-transparent hover:text-ink"
            onClick={props.examples}
          >
            Exemplos
          </Button>
          <Button
            variant="ghost"
            class="h-auto px-0 font-normal hover:bg-transparent hover:text-ink"
            onClick={props.webhooks}
          >
            Webhooks
          </Button>
        </nav>
        <div class="flex items-center gap-1 sm:gap-3">
          <ThemeToggle light={props.light} toggle={props.toggle} />
          <Link
            to={isAuthenticated() ? "/admin" : "/auth"}
            class={buttonVariants({ size: "sm" })}
          >
            {isAuthenticated() ? "Painel" : "Entrar"}
          </Link>
          <Button
            aria-label="Menu"
            aria-controls="navigation"
            aria-expanded={menu() ? "true" : "false"}
            variant="ghost"
            size="icon"
            class="size-8 md:hidden"
            onClick={() => setMenu((v) => !v)}
          >
            <Menu />
          </Button>
        </div>
      </div>
    </header>
  );
}
