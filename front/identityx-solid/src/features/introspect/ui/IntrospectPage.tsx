import { useQuery } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button } from "@trieoh/ui-solid";
import {
  Match,
  Show,
  Switch,
  createMemo,
  createSignal,
  onCleanup,
} from "solid-js";
import ScanSearch from "~icons/lucide/scan-search";
import { LoadError } from "@/features/admin/shell/LoadError";
import { PublicPage } from "@/features/admin/shell/PublicPage";
import { httpStatus } from "@/features/admin/shell/errors";
import { identityQueryOptions, signatureQueryOptions } from "../api";
import { identityClaims, tokenClaims } from "../model/claims";
import { readCredential } from "../model/credential";
import { tokenVerdict, type Verdict } from "../model/verdict";
import { Contents } from "./Contents";
import { CredentialField, pieceColor } from "./CredentialField";
import { VerdictCard } from "./VerdictCard";

export function IntrospectPage(props: { organizationId?: string }) {
  const { auth, isAuthenticated } = useAuth();
  const [value, setValue] = createSignal("");
  // Who to ask IdentityX about, set only once the person asks for it.
  const [source, setSource] = createSignal<{ apiKey?: string }>();
  const credential = createMemo(() => readCredential(value()));
  const token = createMemo(() => {
    const current = credential();
    return current.kind === "token" ? current.token : undefined;
  });
  const apiKey = () => {
    const current = credential();
    return current.kind === "api-key" ? current.key : undefined;
  };
  const unreadable = () => {
    const current = credential();
    return current.kind === "unreadable" ? current.reason : undefined;
  };

  const signature = useQuery(() => signatureQueryOptions(token()));
  const identity = useQuery(() => identityQueryOptions(auth, source()));

  // A token can expire while it is on screen.
  const [now, setNow] = createSignal(Date.now());
  const clock = setInterval(() => setNow(Date.now()), 1000);
  onCleanup(() => clearInterval(clock));

  function change(next: string) {
    setValue(next);
    setSource(undefined);
  }

  const verdict = (): Verdict | undefined => {
    const current = token();
    const check = signature().data;
    return current && check ? tokenVerdict(current, check, now()) : undefined;
  };
  /** IdentityX answered that it does not take this credential. */
  const refused = () =>
    [400, 401, 403, 404].includes(httpStatus(identity().error) ?? 0);

  return (
    <PublicPage
      organizationId={props.organizationId}
      seed="introspect"
      icon={<ScanSearch />}
      title="Introspect"
      description="See what an IdentityX token or API key says, and check that it's genuine."
    >
      <div class="grid items-start gap-5 lg:grid-cols-[minmax(0,5fr)_minmax(0,6fr)] lg:gap-6">
        <form
          class="space-y-3 lg:sticky lg:top-21"
          onSubmit={(event) => {
            event.preventDefault();
            const key = apiKey();
            if (key) setSource({ apiKey: key });
          }}
        >
          <CredentialField value={value()} onChange={change} />
          <Show when={apiKey()}>
            <Button type="submit" class="w-full" disabled={identity().isFetching}>
              {identity().isFetching ? "Checking…" : "Check key"}
            </Button>
          </Show>
          <p class="px-1 text-xs leading-relaxed text-muted-foreground">
            Tokens are read in your browser and never sent anywhere. An API key
            is sent to IdentityX only when you press Check key.
          </p>
        </form>

        <div class="min-w-0 space-y-4">
          <Switch
            fallback={
              <div class="flex flex-col items-center gap-3 rounded-2xl border border-dashed border-border px-6 py-10 text-center lg:min-h-64 lg:justify-center">
                <span class="grid size-11 place-items-center rounded-xl border border-border bg-card text-muted-foreground">
                  <ScanSearch class="size-5" aria-hidden="true" />
                </span>
                <p class="max-w-72 text-[13px] leading-relaxed text-muted-foreground">
                  {apiKey()
                    ? "Press Check key to see who it belongs to."
                    : "Paste a token or an API key to see what's inside."}
                </p>
                <Show when={isAuthenticated() && !value()}>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    onClick={() => setSource({})}
                  >
                    Use my session
                  </Button>
                </Show>
              </div>
            }
          >
            <Match when={token()}>
              {(current) => (
                <>
                  <Show
                    when={!signature().isError}
                    fallback={
                      <LoadError
                        variant="card"
                        what="the public keys"
                        error={signature().error}
                        onRetry={() => void signature().refetch()}
                      />
                    }
                  >
                    <Show when={verdict()} fallback={<Checking />}>
                      {(result) => <VerdictCard verdict={result()} />}
                    </Show>
                  </Show>
                  <Contents
                    claims={tokenClaims(current())}
                    json={[
                      {
                        title: "Header",
                        value: current().header,
                        color: pieceColor.header,
                      },
                      {
                        title: "Payload",
                        value: current().payload,
                        color: pieceColor.payload,
                      },
                    ]}
                  />
                </>
              )}
            </Match>
            <Match when={unreadable()}>
              {(reason) => (
                <VerdictCard
                  verdict={{
                    tone: "destructive",
                    title: "This can't be read",
                    detail: reason(),
                  }}
                />
              )}
            </Match>
            <Match when={source() && identity().data}>
              {(data) => (
                <>
                  <VerdictCard
                    verdict={{
                      tone: "success",
                      title: apiKey() ? "Valid API key" : "Active session",
                      detail: apiKey()
                        ? "IdentityX accepts this key."
                        : "This is who IdentityX sees when you use this browser.",
                    }}
                  />
                  <Contents
                    claims={identityClaims(data())}
                    json={[{ title: "Response", value: data() }]}
                  />
                </>
              )}
            </Match>
            <Match when={source() && identity().isError}>
              <Show
                when={refused()}
                fallback={
                  <LoadError
                    what="the answer"
                    error={identity().error}
                    onRetry={() => void identity().refetch()}
                  />
                }
              >
                <VerdictCard
                  verdict={{
                    tone: "destructive",
                    title: apiKey() ? "Invalid API key" : "No active session",
                    detail: apiKey()
                      ? "IdentityX doesn't accept this key. It may be mistyped or revoked."
                      : "Your session has ended. Sign in again.",
                  }}
                />
              </Show>
            </Match>
            <Match when={source()}>
              <Checking />
            </Match>
          </Switch>
        </div>
      </div>
    </PublicPage>
  );
}

function Checking() {
  return (
    <div
      role="status"
      class="rounded-2xl border border-border bg-card p-4 text-[13px] text-muted-foreground"
    >
      Checking…
    </div>
  );
}
