import { Link } from "@tanstack/solid-router";
import { Button } from "@trieoh/ui-solid";
import Sun from "~icons/lucide/sun";
import Moon from "~icons/lucide/moon";

export function Brand(props: { onClick?: () => void }) {
  return (
    <Link
      to="/"
      onClick={props.onClick}
      class="flex items-center gap-2 font-heading text-xl font-semibold tracking-tighter md:text-2xl"
    >
      <img alt="" src="/giro.svg" class="size-6 md:size-8" />
      Payssage
    </Link>
  );
}
export function ThemeToggle(props: { light: boolean; toggle: () => void }) {
  return (
    <Button
      size="icon"
      variant="outline"
      class="max-sm:size-8 max-sm:border-0"
      aria-label={props.light ? "Usar tema escuro" : "Usar tema claro"}
      onClick={props.toggle}
    >
      {props.light ? <Moon /> : <Sun />}
    </Button>
  );
}
