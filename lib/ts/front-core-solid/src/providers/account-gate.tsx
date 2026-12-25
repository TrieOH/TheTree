import {
  currentBlock,
  subscribeBlock,
} from "@trieoh/front-core/auth/bff/client";
import { BlockedAccount } from "./account-actions";
import {
  acceptPlatformLegalDocument,
  acceptProjectLegalDocument,
  getMyDataExport,
  getMyLegalDocuments,
  postDeactivate,
} from "@trieoh/identityx-api";
import type { LegalStatus } from "@trieoh/identityx-api/schemas";
import {
  AuthLayout,
  AuthUIProvider,
  Heading,
  ModernSetPassword,
  useAuth,
  useAuthUI,
} from "@trieoh/identityx-sdk-ts-solid";
import { Button, Dialog, Toaster, toast } from "@trieoh/ui-solid";
import {
  createEffect,
  createSignal,
  For,
  Show,
  onCleanup,
  type Component,
  type ParentProps,
} from "solid-js";
import {
  fetchLegalDocument,
  legalLabel,
  legalText,
  type LegalLocale,
  type LegalUrls,
} from "../lib/legal-documents";

type PasswordPageProps = ParentProps<{ title: string; description: string }>;

const DefaultPasswordPage: Component<PasswordPageProps> = (props) => (
  <AuthLayout>
    <div class="z-10 flex w-full max-w-md flex-col">
      <Heading
        compact={false}
        title={props.title}
        subtitle={props.description}
      />
      {props.children}
    </div>
  </AuthLayout>
);

/**
 * Blocks the app behind the SDK's set-password screen while the signed-in
 * account has no password, and handles pending / overdue legal document
 * acceptances (including data export and account deactivation on the blocked screen).
 */
export interface AccountGateProps {
  locale: "pt" | "en";
  /** Project ID when running inside a project app (Univents, Informd, Payssage). Omit for IdentityX platform. */
  projectId?: string;
  /** Same-site pages with the full documents. They stay readable while the app is blocked. */
  legalUrls?: LegalUrls;
  subscribePath?: (update: () => void) => () => void;
  publicPath?: (path: string) => boolean;
  /** Wraps the set-password form. Defaults to the SDK's auth layout. */
  passwordPage?: Component<PasswordPageProps>;
  /** The password was saved and the app is unblocked. Optional, e.g. for a toast. */
  onPasswordSet?: () => void;
  /** The user chose to sign out. Defaults to going to `/auth`. */
  onSignOut?: () => void;
  /** Saving the password failed. Defaults to an error toast. */
  onFailed?: (message: string, trace?: string[]) => void;
}

export function AccountGate(props: ParentProps<AccountGateProps>) {
  const { auth, isAuthenticated } = useAuth();
  const [block, setBlock] = createSignal(currentBlock());
  onCleanup(subscribeBlock(() => setBlock(currentBlock())));
  const [required, setRequired] = createSignal(false);
  const [passwordSet, setPasswordSet] = createSignal(false);
  const [legalDocs, setLegalDocs] = createSignal<LegalStatus[]>([]);
  const [legalBlocked, setLegalBlocked] = createSignal(false);
  // The language each pending document is shown in. Portuguese unless listed.
  const [languages, setLanguages] = createSignal<
    Partial<Record<string, LegalLocale>>
  >({});
  const [acceptingKind, setAcceptingKind] = createSignal<string | null>(null);
  const [exporting, setExporting] = createSignal(false);
  const [deactivating, setDeactivating] = createSignal(false);
  const [confirmingClose, setConfirmingClose] = createSignal(false);
  const [pathname, setPathname] = createSignal(window.location.pathname);

  const trackPath = () => setPathname(window.location.pathname);

  if (props.subscribePath) onCleanup(props.subscribePath(trackPath));

  const requirePassword = () => {
    setPasswordSet(false);
    setRequired(true);
  };
  const requireLegal = () => {
    trackPath();
    setLegalBlocked(true);
    void loadLegalStatus();
  };

  window.addEventListener("identityx:password-required", requirePassword);
  window.addEventListener("identityx:legal-overdue", requireLegal);
  // Browsers without the Navigation API catch up on the next refused request.
  const navigation = (window as { navigation?: EventTarget }).navigation;
  navigation?.addEventListener("currententrychange", trackPath);
  window.addEventListener("popstate", trackPath);
  onCleanup(() => {
    window.removeEventListener("identityx:password-required", requirePassword);
    window.removeEventListener("identityx:legal-overdue", requireLegal);
    navigation?.removeEventListener("currententrychange", trackPath);
    window.removeEventListener("popstate", trackPath);
  });

  async function shownLanguages(items: LegalStatus[]) {
    if (props.locale === "pt") return {};
    const shown = await Promise.all(
      items
        .filter((item) => item.needs_acceptance)
        .map(async ({ kind }) => {
          const document = await fetchLegalDocument(
            kind,
            props.projectId,
          ).catch(() => null);
          return document
            ? [[kind, legalText(document, props.locale).language]]
            : [];
        }),
    );
    return Object.fromEntries(shown.flat());
  }

  async function loadLegalStatus() {
    try {
      const res = await getMyLegalDocuments();
      if (res.status === 200) {
        const items = res.data.items ?? [];
        setLanguages(await shownLanguages(items));
        setLegalDocs(items);
        const due = Date.parse(auth.profile()?.legal_acceptance_due ?? "");
        setLegalBlocked(
          Boolean(res.data.blocked) ||
            (due <= Date.now() && items.some((d) => d.needs_acceptance)),
        );
      }
    } catch {
      // Ignore if endpoint is unavailable on older API versions.
    }
  }

  createEffect(
    () => isAuthenticated(),
    (authed) => {
      if (authed) {
        void loadLegalStatus();
      } else {
        setLegalDocs([]);
        setLegalBlocked(false);
      }
    },
  );

  const legalUrl = (kind: LegalStatus["kind"]) => props.legalUrls?.[kind];
  const readingDocument = () =>
    props.publicPath?.(pathname()) ||
    Object.values(props.legalUrls ?? {}).includes(
      pathname().replace(/(.)\/$/, "$1"),
    );
  const pendingDocs = () =>
    legalDocs()
      .filter((d) => d.needs_acceptance)
      .sort(
        (a, b) =>
          (a.deadline ? Date.parse(a.deadline) : Infinity) -
          (b.deadline ? Date.parse(b.deadline) : Infinity),
      );
  const pendingSignUpDocs = () =>
    pendingDocs()
      .filter((d) => d.kind === "terms" || d.kind === "privacy_policy")
      .map((d) => ({
        document: d.kind as "terms" | "privacy_policy",
        version: d.current_version,
        label: legalLabel(d.kind, props.locale),
        url: legalUrl(d.kind),
        language: languages()[d.kind] ?? "pt",
      }));

  async function acceptDocument(doc: LegalStatus) {
    setAcceptingKind(doc.kind);
    try {
      const body = {
        version: doc.current_version,
        language: languages()[doc.kind] ?? "pt",
      };
      if (props.projectId && doc.kind !== "project_agreement") {
        await acceptProjectLegalDocument(
          props.projectId,
          doc.kind as "terms" | "privacy_policy",
          body,
        );
      } else {
        await acceptPlatformLegalDocument(doc.kind, body);
      }
      const refreshed = await auth.refresh();
      if (!refreshed.success) throw new Error(refreshed.message);
      toast.success(
        props.locale === "pt"
          ? `${legalLabel(doc.kind, props.locale)} aceito.`
          : `Accepted ${legalLabel(doc.kind, props.locale)}.`,
      );
      await loadLegalStatus();
    } catch {
      await loadLegalStatus();
      toast.error(
        props.locale === "pt"
          ? "Não foi possível registrar o aceite. Tente novamente."
          : "Could not record acceptance. Please try again.",
      );
    } finally {
      setAcceptingKind(null);
    }
  }

  async function handleExportData() {
    setExporting(true);
    try {
      const res = await getMyDataExport();
      if (res.status === 200) {
        const blob = new Blob([JSON.stringify(res.data, null, 2)], {
          type: "application/json",
        });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = "my-data-export.json";
        a.click();
        URL.revokeObjectURL(url);
      }
    } catch {
      toast.error(
        props.locale === "pt"
          ? "Não foi possível exportar seus dados."
          : "Could not export your data.",
      );
    } finally {
      setExporting(false);
    }
  }

  async function handleDeactivate() {
    setDeactivating(true);
    try {
      await postDeactivate({});
      await auth.logout({ forceLogout: true });
      (props.onSignOut ?? (() => window.location.replace("/auth")))();
    } catch {
      toast.error(
        props.locale === "pt"
          ? "Não foi possível encerrar a conta."
          : "Could not close your account.",
      );
    } finally {
      setDeactivating(false);
    }
  }

  const acceptLabel = (kind: LegalStatus["kind"]) => {
    if (acceptingKind() === kind)
      return props.locale === "pt" ? "Aceitando…" : "Accepting…";
    return props.locale === "pt" ? "Aceitar" : "Accept";
  };

  createEffect(
    () => auth.profile()?.legal_acceptance_due ?? pendingDocs()[0]?.deadline,
    (due) => {
      if (!due) return;
      const deadline = Date.parse(due);
      if (!Number.isFinite(deadline)) return;
      let timer: ReturnType<typeof setTimeout>;
      function check() {
        const remaining = deadline - Date.now();
        if (remaining <= 0) requireLegal();
        else timer = setTimeout(check, Math.min(remaining, 2147483647));
      }
      check();
      return () => clearTimeout(timer);
    },
  );

  const PasswordPage = props.passwordPage ?? DefaultPasswordPage;
  const locale = () => (props.locale === "pt" ? "pt-BR" : "en");
  const needsPassword = () =>
    !passwordSet() &&
    (required() ||
      (isAuthenticated() && auth.profile()?.has_password === false));

  return (
    <Show
      when={readingDocument() || (!block() && !needsPassword())}
      fallback={
        <Show
          when={block()}
          fallback={
            <AuthUIProvider locale={locale()}>
              <PasswordPageContent
                page={PasswordPage}
                legalDocuments={pendingSignUpDocs()}
                onVersionOutdated={loadLegalStatus}
                onPasswordSet={() => {
                  setPasswordSet(true);
                  setRequired(false);
                  void loadLegalStatus();
                  props.onPasswordSet?.();
                }}
                onSignOut={props.onSignOut}
                onFailed={props.onFailed}
              />
              <Toaster />
            </AuthUIProvider>
          }
        >
          {(problem) => (
            <BlockedAccount
              locale={props.locale}
              problem={problem()}
              onSignOut={props.onSignOut}
            />
          )}
        </Show>
      }
    >
      <Show
        when={!legalBlocked() || readingDocument()}
        fallback={
          <AuthUIProvider locale={locale()}>
            <AuthLayout>
              <div class="z-10 flex w-full max-w-md flex-col">
                <Heading
                  compact={false}
                  title={
                    props.locale === "pt"
                      ? "Aceite necessário para continuar"
                      : "Acceptance required to continue"
                  }
                  subtitle={
                    props.locale === "pt"
                      ? "O prazo para aceitar a nova versão dos documentos legais expirou. Aceite cada documento para voltar a usar sua conta."
                      : "The deadline to accept the updated legal documents has passed. Accept each document to use your account again."
                  }
                />

                <Show when={!pendingDocs().length}>
                  <Button onClick={() => void loadLegalStatus()}>
                    {props.locale === "pt"
                      ? "Recarregar documentos"
                      : "Reload documents"}
                  </Button>
                </Show>
                <ul class="divide-y divide-border overflow-hidden rounded-xl border border-border bg-card">
                  <For each={pendingDocs()}>
                    {(doc) => (
                      <li class="flex items-center justify-between gap-4 px-4 py-3.5">
                        <div class="min-w-0 space-y-0.5">
                          <p class="text-sm font-medium text-foreground">
                            {legalLabel(doc.kind, props.locale)}
                          </p>
                          <p class="flex flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
                            <span class="tabular-nums">
                              {props.locale === "pt" ? "Versão" : "Version"}{" "}
                              {doc.current_version}
                            </span>
                            <Show when={legalUrl(doc.kind)}>
                              {(url) => (
                                <a
                                  href={url()}
                                  target="_blank"
                                  rel="noreferrer"
                                  class="font-medium text-foreground underline underline-offset-4"
                                >
                                  {props.locale === "pt"
                                    ? "Ler documento"
                                    : "Read document"}
                                </a>
                              )}
                            </Show>
                          </p>
                        </div>
                        <Button
                          size="sm"
                          class="shrink-0"
                          disabled={acceptingKind() !== null}
                          onClick={() => void acceptDocument(doc)}
                        >
                          {acceptLabel(doc.kind)}
                        </Button>
                      </li>
                    )}
                  </For>
                </ul>

                <div class="mt-6 grid gap-2 sm:flex sm:flex-wrap sm:items-center border-t border-border pt-4">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={exporting()}
                    onClick={() => void handleExportData()}
                  >
                    {props.locale === "pt"
                      ? "Baixar meus dados"
                      : "Download my data"}
                  </Button>
                  {/* Each app picks its own destructive tone, and some are too
                      dark for text, so it's mixed with the foreground. */}
                  <Button
                    variant="ghost"
                    size="sm"
                    class="text-[color-mix(in_oklab,var(--color-destructive,var(--destructive))_50%,var(--foreground))]"
                    disabled={deactivating()}
                    onClick={() => setConfirmingClose(true)}
                  >
                    {props.locale === "pt"
                      ? "Encerrar conta"
                      : "Close my account"}
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    class="sm:ml-auto"
                    onClick={async () => {
                      await auth.logout({ forceLogout: true });
                      (
                        props.onSignOut ??
                        (() => window.location.replace("/auth"))
                      )();
                    }}
                  >
                    {props.locale === "pt" ? "Sair" : "Sign out"}
                  </Button>
                </div>
              </div>
            </AuthLayout>
            <Dialog
              open={confirmingClose()}
              role="alertdialog"
              size="sm"
              preventClose={deactivating()}
              onOpenChange={setConfirmingClose}
              title={
                props.locale === "pt"
                  ? "Encerrar sua conta?"
                  : "Close your account?"
              }
              description={
                props.locale === "pt"
                  ? "Sua conta será desativada e você sairá de todos os dispositivos. Se quiser guardar seus dados, baixe antes de continuar."
                  : "Your account will be deactivated and you will be signed out everywhere. To keep your data, download it before you continue."
              }
              footer={
                <>
                  <Button
                    variant="outline"
                    disabled={deactivating()}
                    onClick={() => setConfirmingClose(false)}
                  >
                    {props.locale === "pt" ? "Cancelar" : "Cancel"}
                  </Button>
                  <Button
                    variant="destructive"
                    disabled={deactivating()}
                    onClick={() => void handleDeactivate()}
                  >
                    {props.locale === "pt" ? "Encerrar conta" : "Close account"}
                  </Button>
                </>
              }
            />
            <Toaster />
          </AuthUIProvider>
        }
      >
        <Show
          when={
            isAuthenticated() && !readingDocument() && pendingDocs().length > 0
          }
        >
          <section
            aria-label={
              props.locale === "pt"
                ? "Documentos legais pendentes"
                : "Pending legal documents"
            }
            class="border-b border-warning/40 bg-warning/10 px-4 py-3 text-[13px] text-foreground sm:px-7"
          >
            <div class="mx-auto flex max-w-6xl flex-col gap-3 md:flex-row md:items-center md:justify-between md:gap-6">
              <p class="min-w-0 leading-snug">
                <span class="font-medium">
                  {props.locale === "pt"
                    ? "Há uma nova versão dos documentos legais pendente de aceite."
                    : "A new version of the legal documents requires your acceptance."}
                </span>
                <Show when={pendingDocs()[0]?.deadline}>
                  {(deadline) => (
                    <span class="text-muted-foreground">
                      {" "}
                      {props.locale === "pt" ? "Prazo:" : "Deadline:"}{" "}
                      <time datetime={deadline()} class="whitespace-nowrap">
                        {new Date(deadline()).toLocaleDateString(locale(), {
                          dateStyle: "long",
                        })}
                      </time>
                      .
                    </span>
                  )}
                </Show>
              </p>
              <ul class="flex shrink-0 flex-col gap-2 sm:flex-row sm:flex-wrap sm:gap-x-5">
                <For each={pendingDocs()}>
                  {(doc) => (
                    <li class="flex items-center justify-between gap-2.5">
                      <Show
                        when={legalUrl(doc.kind)}
                        fallback={
                          <span>{legalLabel(doc.kind, props.locale)}</span>
                        }
                      >
                        {(url) => (
                          <a
                            href={url()}
                            target="_blank"
                            rel="noreferrer"
                            class="underline underline-offset-4"
                          >
                            {legalLabel(doc.kind, props.locale)}
                          </a>
                        )}
                      </Show>
                      <Button
                        size="sm"
                        variant="outline"
                        class="bg-background"
                        aria-label={`${props.locale === "pt" ? "Aceitar" : "Accept"} ${legalLabel(doc.kind, props.locale)}`}
                        disabled={acceptingKind() !== null}
                        onClick={() => void acceptDocument(doc)}
                      >
                        {acceptLabel(doc.kind)}
                      </Button>
                    </li>
                  )}
                </For>
              </ul>
            </div>
          </section>
        </Show>
        {props.children}
      </Show>
    </Show>
  );
}

function PasswordPageContent(
  props: {
    page: Component<PasswordPageProps>;
    legalDocuments?: Array<{
      document: "terms" | "privacy_policy";
      version: string;
      label: string;
      url?: string;
      language?: string;
    }>;
    onVersionOutdated?: () => Promise<void>;
  } & Pick<AccountGateProps, "onPasswordSet" | "onSignOut" | "onFailed">,
) {
  const ui = useAuthUI();
  const Page = props.page;
  return (
    <Page
      title={ui.text.setPasswordTitle}
      description={ui.text.setPasswordDescription}
    >
      <ModernSetPassword
        legalDocuments={props.legalDocuments}
        onVersionOutdated={props.onVersionOutdated}
        onSuccess={() => props.onPasswordSet?.()}
        onSignOut={() =>
          (props.onSignOut ?? (() => window.location.replace("/auth")))()
        }
        onFailed={(message, trace) =>
          (props.onFailed ?? ((m) => void toast.error(m)))(message, trace)
        }
      />
    </Page>
  );
}
