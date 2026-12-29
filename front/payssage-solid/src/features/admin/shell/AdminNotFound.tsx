import { Link } from "@tanstack/solid-router";
import { buttonVariants } from "@trieoh/ui-solid";
import { NotFound } from "@/shared/ui/NotFound";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";

/** A page the console doesn't have, with the menus around it. */
export function AdminNotFound() {
  const { search } = useConsoleWorkspace();
  return (
    <NotFound>
      <Link to="/admin" search={search()} class={buttonVariants()}>
        Ir para a visão geral
      </Link>
    </NotFound>
  );
}
