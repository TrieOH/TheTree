import { Link } from "@tanstack/solid-router";
import { buttonVariants } from "@trieoh/ui-solid";
import Logo from "@/shared/ui/Logo";

export function PublicHeader() {
  return (
    <header class="flex h-16 items-center justify-between gap-2 sm:gap-4 sm:pr-10">
      <div class="size-10 shrink-0">
        <Logo home variant="icon" priority imgClassName="object-left" />
      </div>
      <Link to="/organizar" class={buttonVariants({ variant: "ghost", size: "sm" })}>
        Para organizadores
      </Link>
    </header>
  );
}
