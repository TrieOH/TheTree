import {
  accountAction,
  httpBffTransport,
  needsProjectNames,
} from "@trieoh/front-core/auth/bff/client";
import { createSignal } from "solid-js";
import type { LegalLocale } from "../lib/legal-documents";
import { accountText } from "./text";

/** `names`: the account owns personal projects, so their names are needed. `mismatch`: the names typed were wrong. */
export type CloseRefusal = "names" | "mismatch";

/** Data export and account closing, with the confirmation the second one needs. */
export function useAccountActions(props: {
  locale: LegalLocale;
  /** Stands in for the session when the account can't have one. */
  token?: string;
  onClosed: () => void | Promise<void>;
}) {
  const [busy, setBusy] = createSignal(false);
  const [error, setError] = createSignal("");
  const [confirming, setConfirming] = createSignal(false);
  const [refusal, setRefusal] = createSignal<CloseRefusal>();

  const send = (close: boolean, projectNames?: string[]) =>
    accountAction(
      (input) => httpBffTransport.call("request", input),
      close,
      props.token,
      projectNames,
    );

  async function run(action: () => Promise<void>) {
    if (busy()) return;
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (failure) {
      setConfirming(false);
      setError(
        failure instanceof Error
          ? failure.message
          : accountText(props.locale).requestFailed,
      );
    } finally {
      setBusy(false);
    }
  }

  const download = () => run(() => send(false));

  const close = (projectNames: string[]) =>
    run(async () => {
      try {
        await send(true, projectNames);
      } catch (failure) {
        if (!needsProjectNames(failure)) throw failure;
        setRefusal(projectNames.length ? "mismatch" : "names");
        return;
      }
      await props.onClosed();
    });

  function confirm(open: boolean) {
    if (open) setRefusal(undefined);
    setConfirming(open);
  }

  return { busy, error, confirming, refusal, confirm, download, close };
}
