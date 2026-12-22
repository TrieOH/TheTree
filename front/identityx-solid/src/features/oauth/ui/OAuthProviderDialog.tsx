import { saveOAuthProvider } from "../api/mutations";
import type {
  OAuthProviderOutput,
  SupportedOAuthProviders,
} from "@trieoh/identityx-api/schemas";
import { Button, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, createUniqueId, Show, untrack } from "solid-js";
import Link2 from "~icons/lucide/link-2";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { actionError } from "@/features/admin/shell/errors";
import { getFieldErrors } from "@trieoh/front-core-solid/effect-schema";
import {
  createOAuthProviderSchema,
  SUPPORTED_OAUTH_PROVIDERS,
  updateOAuthProviderSchema,
} from "../model";

export function OAuthProviderDialog(props: {
  projectId: string;
  editing?: OAuthProviderOutput;
  configuredProviders: readonly SupportedOAuthProviders[];
  close: () => void;
}) {
  const formId = createUniqueId();
  const isEditing = () => Boolean(props.editing);
  const pendingLabel = () => (isEditing() ? "Saving…" : "Configuring…");
  const submitLabel = () =>
    isEditing() ? "Save changes" : "Configure provider";
  const availableProviders = () =>
    SUPPORTED_OAUTH_PROVIDERS.filter(
      (item) => !props.configuredProviders.includes(item.value),
    );

  const initial = untrack(() => ({
    provider:
      props.editing?.provider ?? availableProviders()[0]?.value ?? "google",
    clientId: props.editing?.client_id ?? "",
    callbackUrl: props.editing?.callback_url ?? "",
  }));

  const [provider, setProvider] = createSignal<SupportedOAuthProviders>(
    initial.provider,
  );
  const [clientId, setClientId] = createSignal(initial.clientId);
  const [clientSecret, setClientSecret] = createSignal("");
  const [callbackUrl, setCallbackUrl] = createSignal(initial.callbackUrl);
  const [fieldErrors, setFieldErrors] = createSignal<
    Partial<Record<"client_id" | "client_secret" | "callback_url", string>>
  >({});
  const [saving, setSaving] = createSignal(false);

  async function submit() {
    if (saving()) return;
    const editing = props.editing;
    const schema = editing
      ? updateOAuthProviderSchema
      : createOAuthProviderSchema;
    const parsed = schema.safeParse({
      provider: provider(),
      client_id: clientId().trim(),
      client_secret: clientSecret().trim() || undefined,
      callback_url: callbackUrl().trim(),
    });
    if (!parsed.success) {
      setFieldErrors(getFieldErrors(parsed));
      return;
    }
    setFieldErrors({});
    setSaving(true);
    try {
      await saveOAuthProvider(props.projectId, parsed.data, editing?.id);
      toast.success(
        editing ? "OAuth provider updated." : "OAuth provider configured.",
      );
      props.close();
    } catch (err) {
      toast.error(
        actionError(err, "Could not save OAuth provider. Please try again.", {
          403: "You don’t have permission to manage OAuth providers.",
          404: "Not found, or you no longer have access.",
          409: "This provider is already configured for this project.",
        }),
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      open
      class="font-body sm:max-w-115"
      title={
        <span class="flex items-center gap-3 font-heading text-xl tracking-tight">
          <span class="grid size-9 place-items-center rounded-lg border border-accent/20 bg-accent/10 text-accent">
            <Link2 class="size-5" />
          </span>
          {isEditing()
            ? `Edit ${props.editing?.provider} OAuth`
            : "Configure OAuth provider"}
        </span>
      }
      description={
        isEditing()
          ? "Update credentials or callback URL. Leave client secret blank to keep the current secret."
          : "Enable social sign-in for actors in this project."
      }
      preventClose={saving()}
      onOpenChange={(open) => {
        if (!open && !saving()) props.close();
      }}
      footer={
        <>
          <Button variant="ghost" disabled={saving()} onClick={props.close}>
            Cancel
          </Button>
          <Button type="submit" form={formId} disabled={saving()}>
            {saving() ? pendingLabel() : submitLabel()}
          </Button>
        </>
      }
    >
      <form
        id={formId}
        novalidate
        class="space-y-4 text-sm"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <Show when={!isEditing()}>
          <AccessSelect
            caption="Provider"
            placeholder="Provider"
            aria-label="Provider"
            searchable={false}
            value={provider()}
            options={availableProviders().map((item) => ({
              value: item.value,
              label: item.label,
            }))}
            onChange={(value) => {
              if (value === "google" || value === "github") setProvider(value);
            }}
          />
        </Show>
        <InputLabel
          {...accessInput}
          name="client_id"
          label="Client ID"
          placeholder="Provider client ID"
          required
          value={clientId()}
          error={fieldErrors().client_id}
          onInput={(event) => setClientId(event.currentTarget.value)}
        />
        <InputLabel
          {...accessInput}
          name="client_secret"
          type="password"
          label={
            isEditing()
              ? "Client secret (leave blank to keep current)"
              : "Client secret"
          }
          placeholder={isEditing() ? "••••••••" : "Provider client secret"}
          required={!isEditing()}
          value={clientSecret()}
          error={fieldErrors().client_secret}
          onInput={(event) => setClientSecret(event.currentTarget.value)}
        />
        <InputLabel
          {...accessInput}
          name="callback_url"
          type="url"
          label="Callback URL"
          placeholder="https://app.example.com/auth/google/callback"
          required
          value={callbackUrl()}
          error={fieldErrors().callback_url}
          onInput={(event) => setCallbackUrl(event.currentTarget.value)}
        />
      </form>
    </Dialog>
  );
}
