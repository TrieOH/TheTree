import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import {
  Match,
  Show,
  Switch,
  createMemo,
  type ParentProps,
} from "solid-js";
import type { LegalLocale, LegalUrls } from "../lib/legal-documents";
import { BlockedAccount } from "./blocked-account";
import { DefaultGatePage, type GatePage } from "./gate-page";
import { LegalNotice } from "./legal-notice";
import { LegalOverdue } from "./legal-overdue";
import { SetPassword } from "./set-password";
import { useBlock, usePathname, useRequiredPassword } from "./use-gate-state";
import { useLegalAcceptance } from "./use-legal-acceptance";

export interface AccountGateProps {
  locale: LegalLocale;
  /** Project ID when running inside a project app (Univents, Informd, Payssage). Omit for IdentityX platform. */
  projectId?: string;
  /** Same-site pages with the full documents. They stay readable while the app is blocked. */
  legalUrls?: LegalUrls;
  subscribePath?: (update: () => void) => () => void;
  publicPath?: (path: string) => boolean;
  /** The app's frame for the screens that take its place. Defaults to the SDK's auth layout. */
  page?: GatePage;
  /** The password was saved and the app is unblocked. Optional, e.g. for a toast. */
  onPasswordSet?: () => void;
  /** The user chose to sign out. Defaults to going to `/auth`. */
  onSignOut?: () => void;
  /** Saving the password failed. Defaults to an error toast. */
  onFailed?: (message: string, trace?: string[]) => void;
}

/**
 * Shows the app, or what the account has to solve first: a block, a missing
 * password or legal documents past their deadline.
 */
export function AccountGate(props: ParentProps<AccountGateProps>) {
  const { isAuthenticated } = useAuth();
  const block = useBlock();
  const path = usePathname(props.subscribePath);
  const password = useRequiredPassword();
  const legal = useLegalAcceptance(props, {
    enabled: () => !block(),
    onRecheck: path.update,
  });

  const page: GatePage = (screen) => {
    const Page = props.page ?? DefaultGatePage;
    return <Page {...screen} />;
  };

  /** The documents, and whatever the app leaves open, never get replaced. */
  const open = () =>
    props.publicPath?.(path.pathname()) ||
    Object.values(props.legalUrls ?? {}).includes(
      path.pathname().replace(/(.)\/$/, "$1"),
    );
  const screen = createMemo(() => {
    if (open()) return "app";
    if (block()) return "blocked";
    if (password.required()) return "password";
    return legal.overdue() ? "overdue" : "app";
  });
  const signOut = () =>
    (props.onSignOut ?? (() => window.location.replace("/auth")))();

  return (
    <Switch
      fallback={
        <>
          <Show
            when={isAuthenticated() && !open() && legal.pending().length > 0}
          >
            <LegalNotice locale={props.locale} legal={legal} />
          </Show>
          {props.children}
        </>
      }
    >
      <Match when={screen() === "blocked" && block()}>
        {(problem) => (
          <BlockedAccount
            locale={props.locale}
            page={page}
            problem={problem()}
            onSignOut={props.onSignOut}
          />
        )}
      </Match>
      <Match when={screen() === "password"}>
        <SetPassword
          locale={props.locale}
          legal={legal}
          page={page}
          onSaved={() => {
            password.markSaved();
            void legal.reload();
            props.onPasswordSet?.();
          }}
          onSignOut={signOut}
          onFailed={props.onFailed}
        />
      </Match>
      <Match when={screen() === "overdue"}>
        <LegalOverdue
          locale={props.locale}
          page={page}
          legal={legal}
          onSignOut={signOut}
        />
      </Match>
    </Switch>
  );
}
