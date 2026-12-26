import { clearBlock } from "@trieoh/front-core/auth/bff/client";
import { Button, Card, FormError } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import type { LegalLocale } from "../lib/legal-documents";
import { CloseAccountDialog } from "./close-account-dialog";
import { accountText } from "./text";
import { UsageAnalytics } from "./usage-analytics";
import { useAccountActions } from "./use-account-actions";

type Account = ReturnType<typeof useAccountActions>;

/** Each app picks its own destructive tone, and some are too dark for text, so it's mixed with the foreground. */
const destructiveText =
  "text-[color-mix(in_oklab,var(--color-destructive,var(--destructive))_50%,var(--color-foreground,var(--foreground)))]";

/** The confirmation of closing, and what went wrong with either action. */
function Outcome(props: {
  locale: LegalLocale;
  account: Account;
  restricted?: boolean;
}) {
  return (
    <>
      <FormError>{props.account.error()}</FormError>
      <CloseAccountDialog
        locale={props.locale}
        open={props.account.confirming()}
        busy={props.account.busy()}
        restricted={props.restricted}
        refusal={props.account.refusal()}
        onOpenChange={props.account.confirm}
        onConfirm={(names) => void props.account.close(names)}
      />
    </>
  );
}

/** Quiet export and close buttons, under a screen that asks for something else. */
export function AccountLinks(props: {
  locale: LegalLocale;
  /** Stands in for the session when the account can't have one. */
  token?: string;
  onClosed: () => void | Promise<void>;
}) {
  const text = () => accountText(props.locale);
  const account = useAccountActions(props);
  return (
    <div class="mt-4 space-y-3 text-center">
      <div class="flex flex-wrap items-center justify-center gap-x-1 text-muted-foreground [&>button]:px-2.5 [&>button]:text-[13px]">
        <Button
          variant="ghost"
          size="sm"
          disabled={account.busy()}
          onClick={() => void account.download()}
        >
          {text().download}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          class={destructiveText}
          disabled={account.busy()}
          onClick={() => account.confirm(true)}
        >
          {text().closeAccount}
        </Button>
      </div>
      <Outcome locale={props.locale} account={account} restricted={!!props.token} />
    </div>
  );
}

function Setting(props: {
  title: string;
  description: string;
  action: JSX.Element;
}) {
  return (
    <div class="flex items-center justify-between gap-4 p-4">
      <div class="min-w-0">
        <p class="text-sm font-semibold">{props.title}</p>
        <p class="mt-1 text-xs leading-relaxed text-muted-foreground">
          {props.description}
        </p>
      </div>
      {props.action}
    </div>
  );
}

/** What a person controls about their account, for a settings page. */
export function AccountActions(props: {
  locale: LegalLocale;
  onSignOut?: () => void;
}) {
  const text = () => accountText(props.locale);
  const account = useAccountActions({
    get locale() {
      return props.locale;
    },
    onClosed: () => {
      clearBlock();
      (props.onSignOut ?? (() => location.replace("/")))();
    },
  });
  return (
    <section class="w-full space-y-3 py-4">
      <Card class="divide-y divide-border">
        <UsageAnalytics locale={props.locale} />
        <Setting
          title={text().data.title}
          description={text().data.description}
          action={
            <Button
              variant="outline"
              size="sm"
              class="shrink-0"
              aria-label={text().download}
              disabled={account.busy()}
              onClick={() => void account.download()}
            >
              {text().data.action}
            </Button>
          }
        />
        <Setting
          title={text().closeAccount}
          description={text().closing.summary}
          action={
            <Button
              variant="outline"
              size="sm"
              class={`shrink-0 ${destructiveText}`}
              aria-label={text().closeAccount}
              disabled={account.busy()}
              onClick={() => account.confirm(true)}
            >
              {text().closing.action}
            </Button>
          }
        />
      </Card>
      <Outcome locale={props.locale} account={account} />
    </section>
  );
}
