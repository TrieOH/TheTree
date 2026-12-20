import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import {
  postLogoutAll,
  postChangePassword,
  postChangeEmail,
  listLinkedIdentities,
  getIdentityLinkConnect,
  unlinkIdentity,
} from "@trieoh/identityx-api";
import type { SupportedOAuthProviders } from "@trieoh/identityx-api/schemas";
import { Button, toast } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import { Field, SettingsForm, value } from "@/features/admin/shell/Settings";
import { accountKeys } from "../api/query-keys";
import { httpMessage } from "@/features/admin/shell/errors";
import { signedOut } from "../api/session";
import Key from "~icons/lucide/key-round";
import Mail from "~icons/lucide/mail";
import Monitor from "~icons/lucide/monitor";
import ChevronDown from "~icons/lucide/chevron-down";
import Github from "~icons/lucide/github";

const providers: SupportedOAuthProviders[] = ["google", "github"];
export function Security() {
  const { auth } = useAuth();
  const linked = useQuery(() => ({
    queryKey: accountKeys.linkedIdentities(auth.profile()?.id),
    queryFn: async () => {
      const r = await listLinkedIdentities();
      if (r.status !== 200) throw r;
      return r.data.items;
    },
  }));
  const [busy, setBusy] = createSignal(false);
  async function change(provider: SupportedOAuthProviders, remove: boolean) {
    if (busy()) return;
    setBusy(true);
    try {
      if (remove) {
        if (!confirm("Unlink " + provider + "?")) return;
        await unlinkIdentity(provider);
        await linked().refetch();
      } else {
        const r = await getIdentityLinkConnect(provider);
        if (r.status !== 200) throw r;
        const url = new URL(r.data.url);
        const state = url.searchParams.get("state");
        if (!state || url.protocol !== "https:") throw new Error();
        sessionStorage.setItem("identityx.link." + provider, state);
        location.assign(url.href);
      }
    } catch (e) {
      toast.error(
        httpMessage(e) ??
          "Unable to change linked login. Keep at least one way to sign in.",
      );
    } finally {
      setBusy(false);
    }
  }
  async function changePassword(data: FormData) {
    await postChangePassword({
      current_password: String(data.get("current")),
      new_password: String(data.get("next")),
    });
    signedOut();
  }
  async function changeEmail(data: FormData) {
    await postChangeEmail({ new_email: value(data, "email") });
    toast.success("Confirm both addresses to finish changing your email.");
  }
  async function logoutAll() {
    if (confirm("Sign out of all devices?")) {
      await postLogoutAll();
      signedOut();
    }
  }
  return (
    <>
      <section class="divide-y divide-border overflow-hidden rounded-2xl border border-border bg-card">
        <details class="group" name="credentials">
          <summary class="ix-setting-row">
            <Key class="size-5 text-muted-foreground" />
            <div class="flex-1">
              <h2 class="font-semibold">Change password</h2>
              <p class="mt-1 text-xs text-muted-foreground">
                Changing your password signs you out on all devices.
              </p>
            </div>
            <ChevronDown class="size-4 transition-transform group-open:rotate-180" />
          </summary>
          <SettingsForm
            inline
            title="Change password"
            action="Change password"
            onSave={changePassword}
          >
            <Field
              name="current"
              type="password"
              label="Current password"
              required
            />
            <Field
              name="next"
              type="password"
              label="New password"
              required
              max={72}
            />
          </SettingsForm>
        </details>
        <details class="group" name="credentials">
          <summary class="ix-setting-row">
            <Mail class="size-5 text-muted-foreground" />
            <div class="min-w-0 flex-1">
              <h2 class="font-semibold">Change email</h2>
              <p class="mt-1 truncate text-xs text-muted-foreground">
                {auth.profile()?.email}
              </p>
            </div>
            <ChevronDown class="size-4 transition-transform group-open:rotate-180" />
          </summary>
          <SettingsForm
            inline
            title="Change email"
            action="Send confirmation emails"
            onSave={changeEmail}
          >
            <Field
              name="email"
              type="email"
              label="New email address"
              required
            />
            <p class="text-xs leading-relaxed text-muted-foreground">
              Confirm the links sent to both addresses. You’ll be signed out
              after the second confirmation.
            </p>
          </SettingsForm>
        </details>
      </section>
      <SettingsForm title="Linked logins">
        <Show
          when={linked().data}
          fallback={
            linked().isError ? "Unable to load linked logins." : "Loading…"
          }
        >
          {(items) => (
            <For each={providers}>
              {(provider) => {
                const connected = () =>
                  items().some((item) => item.provider === provider);
                return (
                  <div class="flex items-center justify-between">
                    <div class="flex items-center gap-3">
                      <span class="grid size-10 place-items-center rounded-xl border border-border bg-background">
                        <Show
                          when={provider === "github"}
                          fallback={
                            <svg
                              viewBox="0 0 24 24"
                              class="size-5"
                              aria-hidden="true"
                            >
                              <path
                                fill="#4285f4"
                                d="M22.6 12.3c0-.8-.1-1.5-.2-2.1H12v4h6a5.3 5.3 0 0 1-2.3 3.5v2.7h3.6c2.1-2 3.3-4.7 3.3-8.1Z"
                              />
                              <path
                                fill="#34a853"
                                d="M12 23c3 0 5.5-1 7.3-2.6l-3.6-2.7a6.7 6.7 0 0 1-10-3.5H2v2.9A11 11 0 0 0 12 23Z"
                              />
                              <path
                                fill="#fbbc05"
                                d="M5.7 14.2a6.7 6.7 0 0 1 0-4.4V7H2a11 11 0 0 0 0 10.1Z"
                              />
                              <path
                                fill="#ea4335"
                                d="M12 5.3c1.7 0 3 .6 4.2 1.6l3.2-3.1A11 11 0 0 0 2 7l3.7 2.8A6.7 6.7 0 0 1 12 5.3Z"
                              />
                            </svg>
                          }
                        >
                          <Github class="size-5" />
                        </Show>
                      </span>
                      <div>
                        <p class="font-medium">
                          {provider === "google" ? "Google" : "GitHub"}
                        </p>
                        <p class="text-xs text-muted-foreground">
                          {connected() ? "Connected" : "Not connected"}
                        </p>
                      </div>
                    </div>
                    <Button
                      type="button"
                      aria-label={
                        (connected() ? "Unlink " : "Link ") + provider
                      }
                      variant="outline"
                      disabled={busy()}
                      onClick={() => change(provider, connected())}
                    >
                      {connected() ? "Unlink" : "Link"}
                    </Button>
                  </div>
                );
              }}
            </For>
          )}
        </Show>
      </SettingsForm>
      <section class="ix-setting-row flex-wrap rounded-2xl border border-border bg-card">
        <Monitor class="size-5 text-muted-foreground" />
        <div class="min-w-36 flex-1">
          <h2 class="font-semibold">Active sessions</h2>
          <p class="mt-1 text-xs text-muted-foreground">
            End all sessions, including this one.
          </p>
        </div>
        <Button
          variant="outline"
          class="max-sm:w-full"
          onClick={() =>
            void logoutAll().catch(() => toast.error("Could not end sessions."))
          }
        >
          Sign out everywhere
        </Button>
      </section>
    </>
  );
}
