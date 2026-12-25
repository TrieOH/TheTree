import { useQuery } from "@trieoh/front-core-solid";
import { Button, CopyButton, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { httpMessage } from "@/features/admin/shell/errors";
import { LoadError } from "@/features/admin/shell/LoadError";
import { value } from "@/features/admin/shell/Settings";
import { projectActorsQueryOptions } from "@/features/projects/api";
import { actorName, shortId } from "@/features/projects/model/actor";
import { issueProjectApiKey } from "../api/mutations";

export function CreateApiKeyDialog(props: { projectId: string; close: () => void }) {
  const actors = useQuery(() => projectActorsQueryOptions(props.projectId));
  const [subject, setSubject] = createSignal("");
  const [saving, setSaving] = createSignal(false);
  const [secret, setSecret] = createSignal("");
  const options = () => [
    { value: "", label: "My account" },
    ...(actors().data ?? [])
      .filter((actor) => actor.type === "service" || actor.type === "machine")
      .map((actor) => ({
        value: actor.id,
        label: actorName(actor),
        description: `${actor.type === "service" ? "Service" : "Machine"} · ${shortId(actor.id)}`,
        keywords: `${actor.email ?? ""} ${actor.id}`,
      })),
  ];

  async function submit(form: HTMLFormElement) {
    if (saving() || secret()) return;
    const data = new FormData(form);
    const name = value(data, "name");
    const env = value(data, "env");
    if (!name) return toast.error("Enter a key name.");
    if (!env) return toast.error("Enter an environment.");

    const expiration = value(data, "expires_at");
    const expiresAt = expiration ? new Date(expiration) : undefined;
    if (expiresAt && !(expiresAt.getTime() > Date.now()))
      return toast.error("Choose a future expiration date and time.");

    setSaving(true);
    try {
      setSecret(await issueProjectApiKey(props.projectId, {
        name,
        env,
        expires_at: expiresAt?.toISOString(),
        subject_id: subject() || undefined,
      }));
    } catch (error) {
      toast.error(httpMessage(error) ?? "Could not create this API key. Check the details and try again.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      open
      class="font-body sm:max-w-115"
      title={secret() ? "API key created" : "New API key"}
      preventClose={saving() || !!secret()}
      closable={!secret()}
      onOpenChange={(open) => {
        if (!open && !saving() && !secret()) props.close();
      }}
    >
      <Show
        when={secret()}
        fallback={
          <form class="space-y-4 text-sm" onSubmit={(event) => {
            event.preventDefault();
            void submit(event.currentTarget);
          }}>
            <InputLabel
              {...accessInput}
              name="name"
              label="Key name"
              required
            />
            <InputLabel
              {...accessInput}
              name="env"
              label="Environment"
              placeholder="production"
              required
            />
            <AccessSelect
              caption="Key subject"
              placeholder="My account"
              aria-label="Key subject"
              value={subject()}
              onChange={setSubject}
              searchPlaceholder="Name, email or ID"
              emptyMessage="No service or machine actor matches."
              options={options()}
            />
            <Show when={actors().isError}>
              <LoadError
                variant="row"
                class="rounded-xl border border-border"
                what="service and machine actors"
                error={actors().error}
                onRetry={() => void actors().refetch()}
              />
            </Show>
            <InputLabel
              {...accessInput}
              type="datetime-local"
              name="expires_at"
              label="Expires at (optional, local time)"
            />
            <div class="flex justify-end gap-2">
              <Button type="button" variant="ghost" disabled={saving()} onClick={props.close}>Cancel</Button>
              <Button type="submit" disabled={saving()}>{saving() ? "Creating…" : "Create API key"}</Button>
            </div>
          </form>
        }
      >
        <p>Save this key securely. You won’t be able to view it again.</p>
        <div class="my-4 flex items-center gap-2 rounded-lg bg-muted p-3">
          <code class="min-w-0 break-all">{secret()}</code>
          <CopyButton
            text={secret()}
            label="Copy API key"
            copiedLabel="Copied"
          />
        </div>
        <Button onClick={props.close}>Done</Button>
      </Show>
    </Dialog>
  );
}
