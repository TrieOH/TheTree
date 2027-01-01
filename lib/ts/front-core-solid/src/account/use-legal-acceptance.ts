import { watchLegalDeadlines } from "@trieoh/front-core/auth/bff/client";
import {
  acceptPlatformLegalDocument,
  acceptProjectLegalDocument,
  getMyLegalDocuments,
} from "@trieoh/identityx-api";
import type { LegalStatus } from "@trieoh/identityx-api/schemas";
import { useAuth, type SignUpLegalDocument } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";
import { createEffect, createSignal, onCleanup } from "solid-js";
import {
  fetchLegalDocument,
  legalLabel,
  legalText,
  type LegalLocale,
  type LegalUrls,
} from "../lib/legal-documents";
import { listen } from "../lib/listen";
import { accountText } from "./text";

type SignUpKind = SignUpLegalDocument["document"];

const isSignUpKind = (kind: LegalStatus["kind"]): kind is SignUpKind =>
  kind === "terms" || kind === "privacy_policy";

const deadlineOf = (status: LegalStatus) =>
  status.deadline ? Date.parse(status.deadline) : Infinity;

/** What the signed-in person still has to accept, and whether it already blocks the account. */
export function useLegalAcceptance(
  props: { locale: LegalLocale; projectId?: string; legalUrls?: LegalUrls },
  options: {
    enabled: () => boolean;
    /** Runs before each check that a deadline or a refused request asks for. */
    onRecheck: () => void;
  },
) {
  const { auth, isAuthenticated } = useAuth();
  const [documents, setDocuments] = createSignal<LegalStatus[]>([]);
  const [overdue, setOverdue] = createSignal(false);
  const [accepting, setAccepting] = createSignal(false);
  // The language each pending document is shown in. Portuguese unless listed.
  const [languages, setLanguages] = createSignal<
    Partial<Record<string, LegalLocale>>
  >({});

  const languageOf = (kind: LegalStatus["kind"]) => languages()[kind] ?? "pt";
  const urlOf = (kind: LegalStatus["kind"]) => props.legalUrls?.[kind];

  const pending = () =>
    documents()
      .filter((status) => status.needs_acceptance)
      .sort((a, b) => deadlineOf(a) - deadlineOf(b));

  /** The pending ones, as the SDK's password form asks for them. */
  const signUpDocuments = (): SignUpLegalDocument[] =>
    pending().flatMap(({ kind, current_version }) =>
      isSignUpKind(kind)
        ? [
            {
              document: kind,
              version: current_version,
              label: legalLabel(kind, props.locale),
              url: urlOf(kind),
              language: languageOf(kind),
            },
          ]
        : [],
    );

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

  // Only the newest answer counts, and none after the person signs out.
  let latest = 0;
  onCleanup(() => {
    latest++;
  });

  async function reload() {
    if (isAuthenticated()) await loadDocuments();
  }

  async function loadDocuments() {
    const request = ++latest;
    try {
      const result = await getMyLegalDocuments();
      if (result.status !== 200 || request !== latest) return;
      const items = result.data.items ?? [];
      setOverdue(result.data.blocked === true);
      setDocuments(items);
      const shown = await shownLanguages(items);
      if (request === latest) setLanguages(shown);
    } catch {
      // Ignore if endpoint is unavailable on older API versions.
    }
  }

  function clear() {
    latest++;
    setDocuments([]);
    setOverdue(false);
  }

  function recheck() {
    options.onRecheck();
    void reload();
  }

  listen(window, "identityx:legal-overdue", recheck);

  createEffect(
    () => (isAuthenticated() ? auth.profile()?.id : undefined),
    (id) => (id ? void loadDocuments() : clear()),
  );

  createEffect(
    () => ({
      enabled: isAuthenticated() && options.enabled(),
      due: auth.profile()?.legal_acceptance_due,
      items: documents(),
    }),
    ({ enabled, due, items }) => {
      if (enabled) return watchLegalDeadlines(due, items, recheck);
    },
  );

  async function send({ kind, current_version }: LegalStatus) {
    const body = { version: current_version, language: languageOf(kind) };
    if (props.projectId && isSignUpKind(kind))
      await acceptProjectLegalDocument(props.projectId, kind, body);
    else await acceptPlatformLegalDocument(kind, body);
  }

  /** Records one acceptance per document, for the versions the person ticked. */
  async function accept(ticked: LegalStatus[]) {
    const text = accountText(props.locale).document;
    setAccepting(true);
    try {
      for (const status of ticked) await send(status);
      const refreshed = await auth.refresh();
      if (!refreshed.success) throw new Error(refreshed.message);
      toast.success(text.accepted);
    } catch {
      toast.error(text.acceptFailed);
    } finally {
      await reload();
      setAccepting(false);
    }
  }

  return { pending, overdue, accepting, accept, reload, signUpDocuments, urlOf };
}

export type LegalAcceptance = ReturnType<typeof useLegalAcceptance>;
