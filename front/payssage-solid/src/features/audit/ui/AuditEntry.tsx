import type { AuditEntry } from "@trieoh/payssage-api/schemas";
import { Badge, cn, CopyButton } from "@trieoh/ui-solid";
import { createMemo, For, Show, type ParentProps } from "solid-js";
import Bot from "~icons/lucide/bot";
import ChevronDown from "~icons/lucide/chevron-down";
import Key from "~icons/lucide/key-round";
import User from "~icons/lucide/user-round";
import { dateTimeText } from "@/shared/lib/dates";
import { shortId } from "@/shared/lib/text";
import { actionName, actorName, changesIn } from "../model/audit";

const icons = { person: User, key: Key, payssage: Bot };
/** In a wide list, for the entries and for the names above them. */
export const wideColumns =
  "@3xl:grid-cols-[1rem_minmax(0,1.2fr)_minmax(0,1fr)_minmax(0,1.6fr)_7.5rem_1rem]";

const Detail = (props: ParentProps<{ label: string }>) => (
  <div class="flex min-w-0 flex-wrap gap-x-2">
    <dt class="text-muted-foreground">{props.label}</dt>
    <dd class="min-w-0 wrap-anywhere">{props.children}</dd>
  </div>
);

/** Something that was done, which opens to show what it changed. */
export function Entry(props: {
  entry: AuditEntry;
  actorId?: string;
  /** The wallet it was in, when the list has more than one. */
  wallet?: string;
  /** Shows all that was done to the same thing. */
  onTarget?: (id: string) => void;
}) {
  const Icon = icons[props.entry.actor_kind];
  const actor = () => actorName(props.entry, props.actorId);
  const changes = createMemo(() => changesIn(props.entry));
  const summary = () => {
    const [first, ...others] = changes();
    if (!first) return "";
    const more = others.length ? ` e mais ${others.length}` : "";
    return `${first.name}: ${first.was ? `${first.was} → ` : ""}${first.is}${more}`;
  };
  return (
    <li>
      <details class="group">
        <summary
          class={cn(
            "grid min-h-11 cursor-pointer list-none grid-cols-[1rem_minmax(0,1fr)_auto_1rem] items-center gap-x-3 px-4 py-2 text-sm transition-colors hover:bg-foreground/3 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-ring [&::-webkit-details-marker]:hidden",
            wideColumns,
          )}
        >
          <Icon class="size-4 text-muted-foreground" aria-hidden="true" />
          <span class="flex min-w-0 items-center gap-2">
            <span class="truncate font-medium">
              {actionName(props.entry.action)}
            </span>
            <Show when={props.entry.failed}>
              <Badge
                variant="outline"
                class="border-destructive/40 text-destructive dark:text-destructive-foreground"
              >
                Falhou
              </Badge>
            </Show>
          </span>
          <span
            class="truncate text-[13px] text-muted-foreground @max-3xl:col-start-2 @max-3xl:row-start-2"
            title={props.entry.actor_id ?? undefined}
          >
            {actor()}
          </span>
          <span
            class="truncate text-[13px] text-muted-foreground @max-3xl:hidden"
            title={summary()}
          >
            {summary()}
          </span>
          <time
            datetime={props.entry.occurred_at}
            class="text-right text-xs text-muted-foreground tabular-nums"
          >
            {dateTimeText(props.entry.occurred_at)}
          </time>
          <ChevronDown
            class="size-4 text-muted-foreground transition-transform group-open:rotate-180"
            aria-hidden="true"
          />
        </summary>
        <dl class="grid gap-x-6 gap-y-1.5 border-t border-dashed border-border bg-foreground/2 py-3 pr-4 pl-11 text-[13px] sm:grid-cols-2">
          <For each={changes()}>
            {(change) => (
              <Detail label={change.name}>
                <Show when={change.was}>
                  <s class="text-muted-foreground">{change.was}</s> →{" "}
                </Show>
                {change.is}
              </Detail>
            )}
          </For>
          <Show when={props.wallet}>
            {(name) => <Detail label="Carteira">{name()}</Detail>}
          </Show>
          <Show when={props.entry.claimed_user}>
            {(user) => (
              <Detail label="Em nome de">
                <span title="O app informou quem pediu. Nada comprova isso.">
                  {user()}
                </span>
              </Detail>
            )}
          </Show>
          <Show when={props.entry.ip}>
            {(ip) => <Detail label="IP">{ip()}</Detail>}
          </Show>
          <Show when={props.entry.target_id}>
            {(target) => (
              <Detail label="ID do que mudou">
                <span class="inline-flex items-center gap-1 font-mono">
                  {shortId(target())}
                  <CopyButton
                    size="sm"
                    class="-my-1"
                    text={target()}
                    label="Copiar ID do que mudou"
                  />
                </span>
                <Show when={props.onTarget}>
                  {(open) => (
                    <button
                      type="button"
                      class="ml-1.5 cursor-pointer font-medium text-ink underline-offset-4 hover:underline"
                      onClick={() => open()(target())}
                    >
                      Ver histórico
                    </button>
                  )}
                </Show>
              </Detail>
            )}
          </Show>
        </dl>
      </details>
    </li>
  );
}
