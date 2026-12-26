import { Button, Dialog, TextareaLabel } from "@trieoh/ui-solid";
import { createMemo, createSignal } from "solid-js";
import type { LegalLocale } from "../lib/legal-documents";
import { accountText } from "./text";
import type { CloseRefusal } from "./use-account-actions";

export function CloseAccountDialog(props: {
  locale: LegalLocale;
  open: boolean;
  busy: boolean;
  /** The account can't sign in, so there is no way back once it is closed. */
  restricted?: boolean;
  refusal?: CloseRefusal;
  onOpenChange: (open: boolean) => void;
  onConfirm: (projectNames: string[]) => void;
}) {
  const text = () => accountText(props.locale);
  const [typed, setTyped] = createSignal("");
  const [missing, setMissing] = createSignal(false);
  const asking = createMemo(() => !!props.refusal);
  const names = () =>
    typed()
      .split("\n")
      .map((name) => name.trim())
      .filter(Boolean);
  const error = () => {
    if (missing()) return text().closing.projectsMissing;
    if (props.refusal === "mismatch") return text().closing.projectsMismatch;
  };

  function confirm() {
    if (!asking()) return props.onConfirm([]);
    const list = names();
    setMissing(!list.length);
    if (list.length) props.onConfirm(list);
  }

  return (
    <Dialog
      open={props.open}
      role="alertdialog"
      size="sm"
      preventClose={props.busy}
      onOpenChange={props.onOpenChange}
      title={text().closing.title}
      description={
        asking()
          ? text().closing.withProjects
          : props.restricted
            ? text().closing.restricted
            : text().closing.description
      }
      footer={
        <>
          <Button
            variant="outline"
            disabled={props.busy}
            onClick={() => props.onOpenChange(false)}
          >
            {text().closing.cancel}
          </Button>
          <Button
            variant="destructive"
            disabled={props.busy}
            onClick={confirm}
          >
            {text().closeAccount}
          </Button>
        </>
      }
    >
      {/* Nothing passed when there's nothing to ask: the dialog draws a body for any child. */}
      {asking() ? (
        <TextareaLabel
          name="project-names"
          label={text().closing.projects}
          hint={text().closing.projectsHint}
          error={error()}
          rows={3}
          value={typed()}
          disabled={props.busy}
          onInput={(event) => {
            setMissing(false);
            setTyped(event.currentTarget.value);
          }}
        />
      ) : undefined}
    </Dialog>
  );
}
