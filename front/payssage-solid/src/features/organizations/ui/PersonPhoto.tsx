import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { Avatar, cn } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import User from "~icons/lucide/user-round";
import { personName, type Account } from "../model/people";

/** The photo of someone, their initial, or nobody's face when there is only an ID. */
export const PersonPhoto = (props: { person?: Account; class?: string }) => (
  <Show
    when={props.person?.name || props.person?.email ? props.person : undefined}
    fallback={
      <span
        aria-hidden="true"
        class={cn(
          "grid size-8 shrink-0 place-items-center rounded-full bg-muted text-muted-foreground",
          props.class,
        )}
      >
        <User class="size-1/2" />
      </span>
    }
  >
    {(person) => (
      <Avatar
        name={personName(person())}
        src={resolveStorageUrl(person().photo) || undefined}
        shape="pill"
        class={cn(
          "size-8 border-accent/20 bg-accent/12 text-xs text-ink",
          props.class,
        )}
      />
    )}
  </Show>
);
