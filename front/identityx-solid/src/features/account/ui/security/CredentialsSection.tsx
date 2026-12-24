import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { postChangeEmail, postChangePassword } from "@trieoh/identityx-api";
import { toast } from "@trieoh/ui-solid";
import type { JSX } from "@solidjs/web";
import { Field, SettingsForm, value } from "@/features/admin/shell/Settings";
import { signedOut } from "../../api/session";
import Key from "~icons/lucide/key-round";
import Mail from "~icons/lucide/mail";
import ChevronDown from "~icons/lucide/chevron-down";

function Collapsible(props: {
  icon: JSX.Element;
  title: string;
  description: JSX.Element;
  children: JSX.Element;
}) {
  return (
    <details class="group" name="credentials">
      <summary class="ix-setting-row">
        <span class="shrink-0 text-muted-foreground">{props.icon}</span>
        <div class="min-w-0 flex-1">
          <h2 class="font-semibold">{props.title}</h2>
          <p class="mt-1 truncate text-xs text-muted-foreground">
            {props.description}
          </p>
        </div>
        <ChevronDown class="size-4 transition-transform group-open:rotate-180" />
      </summary>
      {props.children}
    </details>
  );
}

export function CredentialsSection() {
  const { auth } = useAuth();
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
  return (
    <section class="divide-y divide-border overflow-hidden rounded-2xl border border-border bg-card">
      <Collapsible
        icon={<Key class="size-5" />}
        title="Change password"
        description="Changing your password signs you out on all devices."
      >
        <SettingsForm
          inline
          title="Change password"
          action="Change password"
          onSave={changePassword}
        >
          <Field name="current" type="password" label="Current password" required />
          <Field name="next" type="password" label="New password" required max={72} />
        </SettingsForm>
      </Collapsible>
      <Collapsible
        icon={<Mail class="size-5" />}
        title="Change email"
        description={auth.profile()?.email}
      >
        <SettingsForm
          inline
          title="Change email"
          action="Send confirmation emails"
          onSave={changeEmail}
        >
          <Field name="email" type="email" label="New email address" required />
          <p class="text-xs leading-relaxed text-muted-foreground">
            Confirm the links sent to both addresses. You’ll be signed out after
            the second confirmation.
          </p>
        </SettingsForm>
      </Collapsible>
    </section>
  );
}
