import type { ParentProps } from "solid-js";
import Compass from "~icons/lucide/compass";
import { PageStatus } from "./PageStatus";

/**
 * For a page that doesn't exist, with the links that lead out of it as children.
 * The address isn't shown: anyone can write a message in a link, and it would
 * read as if Payssage had said it.
 */
export const NotFound = (props: ParentProps<{ class?: string }>) => (
  <PageStatus
    class={props.class}
    icon={<Compass />}
    title="Página não encontrada"
    description="O endereço pode estar errado, ou a página mudou de lugar."
    actions={props.children}
  />
);
