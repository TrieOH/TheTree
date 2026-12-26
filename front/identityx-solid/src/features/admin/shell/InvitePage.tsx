import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { assertDataResponse } from "@/shared/lib/api-response";
import { refreshMembership } from "../api/invitations";
import { Link, useNavigate } from "@tanstack/solid-router";
import {
  acceptInvitationByToken,
  previewInvitation,
} from "@trieoh/identityx-api";
import type { InvitationPreview } from "@trieoh/identityx-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Avatar, Badge, Button } from "@trieoh/ui-solid";
import { createSignal, onSettled, Show } from "solid-js";
import Check from "~icons/lucide/check";
import LogOut from "~icons/lucide/log-out";
import Mail from "~icons/lucide/mail";
import { httpMessage } from "@/features/admin/shell/errors";

export function InvitePage() {
  const { auth, isAuthenticated, isInitializing } = useAuth();
  const navigate = useNavigate();
  const token = new URLSearchParams(location.search).get("token");
  const [invite, setInvite] = createSignal<InvitationPreview>();
  const [error, setError] = createSignal("");
  const [busy, setBusy] = createSignal(false);

  onSettled(() => {
    if (!token) {
      setError("Missing invitation token.");
      return;
    }
    void previewInvitation({ token })
      .then((r) => {
        assertDataResponse(r);
        setInvite(r.data);
      })
      .catch(() => setError("This invitation is unavailable or has expired."));
  });

  async function switchAccount() {
    await auth.logout({ forceLogout: true });
    location.reload();
  }

  async function accept() {
    if (!token || busy()) return;
    setBusy(true);
    setError("");
    try {
      const result = await acceptInvitationByToken({ token });
      assertDataResponse(result);
      await refreshMembership(result.data);
      const { project_id: projectID, organization_id: organizationID } =
        result.data;
      if (projectID) {
        await navigate({
          to: "/admin/projects/$projectID/actors",
          params: { projectID },
          replace: true,
        });
        return;
      }

      if (!organizationID) {
        setError("This invitation has no project or organization.");
        return;
      }

      await navigate({
        to: "/admin/$organizationID",
        params: { organizationID },
        replace: true,
      });
    } catch (e) {
      setError(
        httpMessage(e) ?? "Use a verified account with the invited email.",
      );
    } finally {
      setBusy(false);
    }
  }

  return (
    <main class="ix grid min-h-svh place-items-center bg-background p-4 text-foreground">
      <section class="w-full max-w-md overflow-hidden rounded-xl border border-border bg-card shadow-sm">
        <Show
          when={invite()}
          fallback={
            <div class="p-6 text-center text-sm text-muted-foreground">
              <Show when={error()} fallback="Loading invitation…">
                <p role="alert" class="text-destructive">
                  {error()}
                </p>
              </Show>
            </div>
          }
        >
          {(item) => (
            <>
              <div class="flex flex-col items-center gap-3 p-6 text-center">
                <Avatar
                  size="lg"
                  shape="pill"
                  name={item().target_name}
                  src={resolveStorageUrl(item().target_pfp_url) || undefined}
                  class="bg-accent/15 text-accent"
                />
                <div class="space-y-1">
                  <div class="flex items-center justify-center gap-2">
                    <h1 class="font-heading text-xl font-semibold tracking-tight">
                      Join {item().target_name}
                    </h1>
                    <Badge variant="outline" class="capitalize">
                      {item().role}
                    </Badge>
                  </div>
                  <p class="text-xs text-muted-foreground">
                    {item().inviter_handle
                      ? `@${item().inviter_handle} invited you`
                      : "You’re invited"}{" "}
                    to this {item().target_kind} · Expires{" "}
                    {new Date(item().expires_at).toLocaleDateString("en")}
                  </p>
                </div>
              </div>

              <div class="space-y-3 border-t border-border bg-background/30 p-5">
                <Show when={error()}>
                  <p
                    role="alert"
                    class="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-xs text-destructive"
                  >
                    {error()}
                  </p>
                </Show>

                <Show when={!isInitializing()}>
                  <Show
                    when={isAuthenticated()}
                    fallback={
                      <div class="space-y-2 text-center">
                        <p class="text-xs text-muted-foreground">
                          Sign in with a verified account using the invited
                          email address.
                        </p>
                        <Link
                          to="/auth"
                          search={{
                            redirect: location.pathname + location.search,
                          }}
                          class="inline-flex h-9 w-full items-center justify-center rounded-lg bg-accent px-4 text-sm font-medium text-accent-foreground transition-colors hover:bg-accent/90"
                        >
                          Sign in or sign up
                        </Link>
                      </div>
                    }
                  >
                    <p class="text-center text-xs text-muted-foreground">
                      Signed in as{" "}
                      <strong class="text-foreground">
                        {auth.profile()?.email}
                      </strong>
                    </p>
                    <div class="flex flex-col gap-2">
                      <Button
                        class="w-full"
                        disabled={busy()}
                        onClick={() => void accept()}
                      >
                        <Check class="size-4" aria-hidden="true" />
                        {busy() ? "Accepting…" : "Accept invitation"}
                      </Button>
                      <div class="flex items-center justify-between gap-2 pt-1 text-xs">
                        <Button
                          variant="link"
                          size="sm"
                          onClick={() => void switchAccount()}
                          class="gap-1 px-0 text-xs font-normal text-muted-foreground hover:text-foreground"
                        >
                          <LogOut class="size-3.5" aria-hidden="true" />
                          Switch account
                        </Button>
                        <Link
                          to="/auth/resend-verification"
                          class="inline-flex items-center gap-1 text-muted-foreground hover:text-foreground"
                        >
                          <Mail class="size-3.5" aria-hidden="true" />
                          Resend verification
                        </Link>
                      </div>
                    </div>
                  </Show>
                </Show>
              </div>
            </>
          )}
        </Show>
      </section>
    </main>
  );
}
