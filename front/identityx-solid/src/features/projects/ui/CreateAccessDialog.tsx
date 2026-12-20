import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { createActor, createAPIKey } from "@trieoh/identityx-api";
import type { Actor, ActorType } from "@trieoh/identityx-api/schemas";
import { appQueryClient } from "@/shared/lib/query-client";
import { useQuery } from "@trieoh/front-core-solid";
import {
  Button,
  CopyButton,
  Dialog,
  InputLabel,
  toast,
} from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";
import { projectActorsQueryOptions, projectKeys } from "../api";

export function CreateAccessDialog(props: {
  projectId: string;
  kind: "actor" | "API key";
  close: () => void;
  refresh: () => void;
}) {
  const key = () => props.kind === "API key";
  const actors = useQuery(() => ({
    ...projectActorsQueryOptions(props.projectId),
    enabled: key(),
  }));
  const [type, setType] = createSignal<ActorType>("service");
  const [subject, setSubject] = createSignal("");
  const [saving, setSaving] = createSignal(false);
  const [secret, setSecret] = createSignal("");
  const options = () => [
    { value: "", label: "My account" },
    ...(actors().data ?? [])
      .filter((actor) => actor.type === "service" || actor.type === "machine")
      .map((actor) => ({
        value: actor.id,
        label: actor.email || actor.id,
      })),
  ];

  async function submit(form: HTMLFormElement) {
    if (saving() || secret()) return;
    const data = new FormData(form);
    const field = (name: string) => String(data.get(name) ?? "").trim();
    if (key() && !field("name")) return toast.error("Enter a key name.");
    if (key() && !field("env")) return toast.error("Enter an environment.");
    if (!key() && type() === "human" && !field("email"))
      return toast.error("Enter an email address.");
    const expiration = field("expires_at");
    const expiresAt = expiration ? new Date(expiration) : undefined;
    if (expiresAt && !(expiresAt.getTime() > Date.now()))
      return toast.error("Choose a future expiration date and time.");
    setSaving(true);
    try {
      if (key()) {
        const result = await createAPIKey(props.projectId, {
          name: field("name"),
          env: field("env"),
          expires_at: expiresAt?.toISOString(),
          subject_id: subject() || undefined,
        });
        if (!("raw_key" in result.data) || !result.data.raw_key) throw result;
        setSecret(result.data.raw_key);
        props.refresh();
      } else {
        const result = await createActor(props.projectId, {
          type: type(),
          auth_method: type() === "human" ? "password" : "api_key",
          email: field("email") || undefined,
        });
        if (result.status === 201 && result.data) {
          appQueryClient.setQueryData<Actor[]>(
            projectKeys.actors(props.projectId),
            (prev) => (prev ? [...prev, result.data] : [result.data]),
          );
        } else {
          props.refresh();
        }
        toast.success("Actor created.");
        props.close();
      }
    } catch (err) {
      const status = httpStatus(err);
      const message =
        httpMessage(err) ??
        (status === 404 ? "Not found, or you no longer have access." : status === 403 ? "You don’t have permission to do this."
          : status === 409
            ? "This entry already exists."
            : "Could not create this " +
              props.kind +
              ". Check the details and try again.");
      toast.error(message);
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      open
      class="font-body sm:max-w-115"
      title={secret() ? "API key created" : "New " + props.kind}
      preventClose={saving() || !!secret()}
      closable={!secret()}
      onOpenChange={(open) => {
        if (!open && !saving() && !secret()) props.close();
      }}
    >
      <Show
        when={secret()}
        fallback={
          <form
            class="space-y-4 text-sm"
            onSubmit={(event) => {
              event.preventDefault();
              void submit(event.currentTarget);
            }}
          >
            <Show
              when={key()}
              fallback={
                <>
                  <AccessSelect
                    caption="Actor type"
                    placeholder="Actor type"
                    aria-label="Actor type"
                    searchable={false}
                    value={type()}
                    options={[
                      { value: "human", label: "Human · Password" },
                      { value: "service", label: "Service · API key" },
                      { value: "machine", label: "Machine · API key" },
                    ]}
                    onChange={(value) => {
                      if (
                        value === "service" ||
                        value === "human" ||
                        value === "machine"
                      )
                        setType(value);
                    }}
                  />
                  <InputLabel
                    {...accessInput}
                    name="email"
                    label={
                      type() === "human"
                        ? "Email address"
                        : "Email address (optional)"
                    }
                    type="email"
                    required={type() === "human"}
                  />
                </>
              }
            >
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
                options={options()}
              />
              <Show when={actors().isError}>
                <p role="alert">Could not load service and machine actors.</p>
              </Show>
              <InputLabel
                {...accessInput}
                type="datetime-local"
                name="expires_at"
                label="Expires at (optional, local time)"
              />
            </Show>
            <div class="flex justify-end gap-2">
              <Button
                type="button"
                variant="ghost"
                disabled={saving()}
                onClick={props.close}
              >
                Cancel
              </Button>
              <Button type="submit" disabled={saving()}>
                {saving() ? "Creating…" : "Create " + props.kind}
              </Button>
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
