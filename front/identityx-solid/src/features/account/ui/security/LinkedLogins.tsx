import { Button, Skeleton } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { LoadError } from "@/features/admin/shell/LoadError";
import { SettingsForm } from "@/features/admin/shell/Settings";
import { linkProviders, useLinkedLogins } from "../../api/linked-logins";
import GithubIcon from "~icons/simple-icons/github";
import GoogleIcon from "~icons/simple-icons/google";

const labels = { google: "Google", github: "GitHub" } as const;
const icons = { google: GoogleIcon, github: GithubIcon } as const;

export function LinkedLogins() {
  const { linked, busy, toggle } = useLinkedLogins();
  return (
    <SettingsForm
      title="Linked logins"
      description="Sign in with these accounts. You must keep at least one way to sign in."
    >
      <Show
        when={linked().data}
        fallback={
          <Show
            when={linked().isError}
            fallback={<Skeleton class="h-28 w-full rounded-xl" />}
          >
            <LoadError
              variant="row"
              class="px-0"
              what="linked logins"
              error={linked().error}
              onRetry={() => void linked().refetch()}
            />
          </Show>
        }
      >
        {(items) => (
          <div class="-my-2 divide-y divide-border">
          <For each={linkProviders}>
            {(provider) => {
              const Icon = icons[provider];
              const connected = () =>
                items().some((item) => item.provider === provider);
              return (
                <div class="flex items-center justify-between gap-3 py-3">
                  <div class="flex min-w-0 items-center gap-3">
                    <span
                      class={
                        "grid size-11 shrink-0 place-items-center rounded-xl border " +
                        (connected()
                          ? "border-emerald-500/30 bg-emerald-500/10 text-foreground"
                          : "border-border bg-card text-muted-foreground")
                      }
                    >
                      <Icon class="size-5" />
                    </span>
                    <div class="min-w-0">
                      <p class="font-medium leading-tight">{labels[provider]}</p>
                      <p class="mt-1 flex items-center gap-1.5 text-xs text-muted-foreground">
                        <span
                          aria-hidden="true"
                          class={
                            "size-1.5 rounded-full " +
                            (connected() ? "bg-emerald-500" : "bg-muted-foreground/40")
                          }
                        />
                        {connected() ? "Connected" : "Not connected"}
                      </p>
                    </div>
                  </div>
                  <Button
                    type="button"
                    aria-label={(connected() ? "Unlink " : "Link ") + provider}
                    variant={connected() ? "ghost" : "outline"}
                    class={connected() ? "text-destructive hover:text-destructive" : undefined}
                    disabled={busy()}
                    onClick={() => toggle(provider, connected())}
                  >
                    {connected() ? "Unlink" : "Link"}
                  </Button>
                </div>
              );
            }}
          </For>
          </div>
        )}
      </Show>
    </SettingsForm>
  );
}
