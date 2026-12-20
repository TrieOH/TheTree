import { upsertProjectProfileSchema } from "@trieoh/identityx-api";
import type { ProjectProfileSchema } from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { Avatar, Badge, Button, cn, CopyButton, toast } from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import Code2 from "~icons/lucide/code-2";
import Plus from "~icons/lucide/plus";
import Save from "~icons/lucide/save";
import SlidersHorizontal from "~icons/lucide/sliders-horizontal";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";
import { Panel } from "@/features/admin/shell/Panel";
import { formatTimestamp } from "@/features/domains/model";
import { projectActorsQueryOptions } from "@/features/projects/api";
import { appQueryClient } from "@/shared/lib/query-client";
import { profileKeys } from "../api/query-keys";
import {
  outdatedProjectProfilesQueryOptions,
  projectProfileSchemaQueryOptions,
} from "../api/schema";
import {
  createFieldId,
  FIELD_PRESETS,
  fieldsFromJsonSchema,
  jsonSchemaFromFields,
  type SchemaField,
} from "../model/schema-builder";
import { JsonEditor } from "./JsonEditor";
import { SchemaFieldRow } from "./SchemaFieldRow";

export function ProjectProfilesPage(props: { projectId: string }) {
  const query = useQuery(() =>
    projectProfileSchemaQueryOptions(props.projectId),
  );
  const [mode, setMode] = createSignal<"builder" | "json" | "outdated">(
    "builder",
  );
  const outdatedQuery = useQuery(() => ({
    ...outdatedProjectProfilesQueryOptions(props.projectId),
    enabled: Boolean(query().data),
  }));
  const outdatedCount = () => outdatedQuery().data?.length ?? 0;
  const actorsQuery = useQuery(() => ({
    ...projectActorsQueryOptions(props.projectId),
    enabled: mode() === "outdated" && outdatedCount() > 0,
  }));
  const actorById = createMemo(() => {
    const map = new Map<string, { email?: string | null; name?: string }>();
    for (const actor of actorsQuery().data ?? []) {
      const metaName =
        typeof actor.metadata?.name === "string" && actor.metadata.name.trim()
          ? actor.metadata.name.trim()
          : undefined;
      map.set(actor.id, { email: actor.email, name: metaName });
    }
    return map;
  });
  const [draftFields, setDraftFields] = createSignal<SchemaField[]>();
  const [draftActive, setDraftActive] = createSignal<boolean>();
  const [rawJson, setRawJson] = createSignal<string>();
  const [jsonError, setJsonError] = createSignal("");
  const [saving, setSaving] = createSignal(false);

  const serverSchema = () => query().data ?? null;
  const serverFields = createMemo(() =>
    fieldsFromJsonSchema(serverSchema()?.schema),
  );
  const fields = () => draftFields() ?? serverFields();
  const active = () => draftActive() ?? serverSchema()?.active ?? true;
  const isDirty = () =>
    draftFields() !== undefined ||
    draftActive() !== undefined ||
    rawJson() !== undefined;

  function updateFields(updater: (prev: SchemaField[]) => SchemaField[]) {
    const next = updater(fields());
    setDraftFields(next);
    setRawJson(undefined);
    setJsonError("");
  }

  function addPreset(preset: (typeof FIELD_PRESETS)[number]) {
    if (fields().some((item) => item.key === preset.key)) {
      toast.error(`Field "${preset.key}" already exists.`);
      return;
    }
    updateFields((prev) => [...prev, { id: createFieldId(), ...preset }]);
  }

  function addCustomField() {
    updateFields((prev) => [
      ...prev,
      {
        id: createFieldId(),
        key: "",
        title: "",
        type: "string",
        required: false,
        description: "",
        options: "",
      },
    ]);
  }

  function switchMode(next: "builder" | "json" | "outdated") {
    if (next === mode()) return;
    if (next === "outdated") {
      setMode("outdated");
      return;
    }
    if (next === "json") {
      setRawJson(JSON.stringify(jsonSchemaFromFields(fields()), null, 2));
      setJsonError("");
      setMode("json");
      return;
    }
    const text = rawJson();
    if (text !== undefined) {
      try {
        const parsed = JSON.parse(text) as Record<string, unknown>;
        setDraftFields(fieldsFromJsonSchema(parsed));
        setRawJson(undefined);
        setJsonError("");
      } catch {
        setJsonError("Fix invalid JSON before switching back to Builder.");
        return;
      }
    }
    setMode("builder");
  }

  async function save() {
    if (saving()) return;
    let schemaPayload: Record<string, unknown>;
    if (mode() === "json" && rawJson() !== undefined) {
      try {
        const parsed = JSON.parse(rawJson()!) as unknown;
        if (!parsed || typeof parsed !== "object" || Array.isArray(parsed)) {
          setJsonError("Schema must be a JSON object.");
          return;
        }
        schemaPayload = parsed as Record<string, unknown>;
      } catch {
        setJsonError("Invalid JSON syntax.");
        return;
      }
    } else {
      const current = fields();
      if (current.some((item) => !item.key.trim())) {
        toast.error("Every field needs a key.");
        return;
      }
      schemaPayload = jsonSchemaFromFields(current);
    }

    setJsonError("");
    setSaving(true);
    try {
      const result = await upsertProjectProfileSchema(props.projectId, {
        schema: schemaPayload,
        active: active(),
      });
      if (result.status === 200) {
        appQueryClient.setQueryData<ProjectProfileSchema | null>(
          profileKeys.projectSchema(props.projectId),
          result.data,
        );
      } else {
        void appQueryClient.invalidateQueries({
          queryKey: profileKeys.projectSchema(props.projectId),
        });
      }
      void appQueryClient.invalidateQueries({
        queryKey: profileKeys.projectOutdated(props.projectId),
      });
      setDraftFields(undefined);
      setDraftActive(undefined);
      setRawJson(undefined);
      toast.success("Profile schema saved.");
    } catch (err) {
      const status = httpStatus(err);
      toast.error(
        httpMessage(err) ??
          (status === 404 ? "Not found, or you no longer have access." : status === 403 ? "You don’t have permission to update the profile schema."
            : "Could not save profile schema. Please try again."),
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <section class="space-y-4">
      <div class="sticky top-14 z-10 -mx-4 flex flex-wrap items-center justify-between gap-3 border-b border-border/40 bg-background/95 px-4 py-2.5 sm:-mx-7 sm:px-7 xl:-mx-10 xl:px-10">
        <div class="space-y-0.5">
          <div class="flex items-center gap-2">
            <h1 class="font-heading text-xl font-semibold tracking-tight">
              Profiles
            </h1>
            <Show
              when={serverSchema()}
              fallback={<Badge variant="muted">Not configured</Badge>}
            >
              {(s) => (
                <Badge variant={s().active ? "success" : "muted"}>
                  v{s().version} · {s().active ? "Active" : "Inactive"}
                </Badge>
              )}
            </Show>
          </div>
          <p class="text-xs text-muted-foreground">
            Define custom profile fields for actors in this project.
          </p>
        </div>

        <div
          class={cn(
            "grid w-full rounded-lg border border-border bg-card p-1 sm:inline-flex sm:w-auto",
            serverSchema() ? "grid-cols-3" : "grid-cols-2",
          )}
        >
          <button
            type="button"
            class={cn(
              "inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
              mode() === "builder"
                ? "bg-accent/15 text-foreground"
                : "text-muted-foreground hover:text-foreground",
            )}
            onClick={() => switchMode("builder")}
          >
            <SlidersHorizontal class="size-3.5" aria-hidden="true" />
            Builder
          </button>
          <button
            type="button"
            class={cn(
              "inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
              mode() === "json"
                ? "bg-accent/15 text-foreground"
                : "text-muted-foreground hover:text-foreground",
            )}
            onClick={() => switchMode("json")}
          >
            <Code2 class="size-3.5" aria-hidden="true" />
            JSON
          </button>
          <Show when={serverSchema()}>
            <button
              type="button"
              class={cn(
                "inline-flex items-center justify-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium transition-colors",
                mode() === "outdated"
                  ? "bg-accent/15 text-foreground"
                  : "text-muted-foreground hover:text-foreground",
              )}
              onClick={() => switchMode("outdated")}
            >
              <AlertTriangle
                class={cn(
                  "size-3.5",
                  outdatedCount() > 0 ? "text-warning" : "text-muted-foreground",
                )}
                aria-hidden="true"
              />
              Outdated
              <Show when={outdatedCount() > 0}>
                <span class="rounded bg-warning/15 px-1.5 py-0.5 text-xs font-semibold text-warning">
                  {outdatedCount()}
                </span>
              </Show>
            </button>
          </Show>
        </div>
      </div>

      <Show
        when={mode() !== "outdated"}
        fallback={
          <Show when={serverSchema()}>
            {(schema) => (
              <div class="overflow-hidden rounded-xl border border-border bg-card">
                <Show
                  when={outdatedCount() > 0}
                  fallback={
                    <div class="flex flex-col items-center gap-2 p-8 text-center">
                      <CheckCircle2
                        class="size-6 text-success"
                        aria-hidden="true"
                      />
                      <p class="text-sm font-medium text-foreground">
                        All actor profiles are up to date
                      </p>
                      <p class="text-xs text-muted-foreground">
                        No actors are behind schema v{schema().version}.
                      </p>
                    </div>
                  }
                >
                  <div class="hidden grid-cols-[minmax(0,1.4fr)_180px_170px_96px] gap-4 border-b border-border bg-background/40 px-5 py-2 text-xs font-medium uppercase tracking-wider text-muted-foreground sm:grid">
                    <span>Actor</span>
                    <span>Actor ID</span>
                    <span>Updated</span>
                    <span class="text-right">Version</span>
                  </div>
                  <div class="divide-y divide-border text-xs">
                    <For each={outdatedQuery().data ?? []}>
                      {(profile) => {
                        const actor = () => actorById().get(profile.actor_id);
                        const label = () =>
                          profile.handle?.trim() ||
                          actor()?.name ||
                          actor()?.email ||
                          profile.actor_id;
                        return (
                          <div class="grid grid-cols-1 gap-2 px-4 py-3 sm:grid-cols-[minmax(0,1.4fr)_180px_170px_96px] sm:items-center sm:gap-4 sm:px-5">
                            <div class="flex min-w-0 items-center justify-between gap-3">
                              <div class="flex min-w-0 items-center gap-3">
                                <Avatar
                                  src={profile.pfp_url ?? undefined}
                                  name={label()}
                                  class="size-8 shrink-0 rounded-full border-none bg-accent/15 text-accent"
                                />
                                <div class="min-w-0">
                                  <p class="truncate text-sm font-medium text-foreground">
                                    {label()}
                                  </p>
                                  <Show
                                    when={
                                      actor()?.email &&
                                      actor()?.email !== label()
                                    }
                                  >
                                    <p class="truncate text-xs text-muted-foreground">
                                      {actor()?.email}
                                    </p>
                                  </Show>
                                </div>
                              </div>
                              <Badge variant="warning" class="sm:hidden">
                                v{profile.schema_version} → v{schema().version}
                              </Badge>
                            </div>

                            <div class="flex items-center gap-1 pl-11 font-mono text-xs text-muted-foreground sm:pl-0">
                              <span>
                                {profile.actor_id.slice(0, 8)}…
                                {profile.actor_id.slice(-4)}
                              </span>
                              <CopyButton
                                text={profile.actor_id}
                                label="Copy actor ID"
                                copiedLabel="Copied"
                              />
                            </div>

                            <span class="pl-11 text-xs text-muted-foreground sm:pl-0">
                              {formatTimestamp(profile.updated_at)}
                            </span>

                            <div class="hidden justify-end sm:flex">
                              <Badge variant="warning">
                                v{profile.schema_version} → v{schema().version}
                              </Badge>
                            </div>
                          </div>
                        );
                      }}
                    </For>
                  </div>
                </Show>
              </div>
            )}
          </Show>
        }
      >
        <Panel query={query}>
        {() => (
          <div class="overflow-hidden rounded-xl border border-border bg-card">
            <Show
              when={mode() === "builder"}
              fallback={
                <JsonEditor
                  disabled={saving()}
                  value={
                    rawJson() ??
                    JSON.stringify(jsonSchemaFromFields(fields()), null, 2)
                  }
                  error={jsonError()}
                  onInput={(value) => {
                    setRawJson(value);
                    setJsonError("");
                  }}
                />
              }
            >
              <div>
                <div class="flex flex-col gap-2.5 border-b border-border bg-background/30 px-4 py-3 lg:flex-row lg:items-center lg:justify-between">
                  <div class="flex items-center justify-between gap-2 lg:order-2">
                    <span class="text-xs font-medium text-muted-foreground lg:hidden">
                      Quick add
                    </span>
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      disabled={saving()}
                      onClick={addCustomField}
                    >
                      <Plus class="size-4" aria-hidden="true" />
                      Add field
                    </Button>
                  </div>
                  <div class="flex items-center gap-1.5 overflow-x-auto pb-0.5 lg:order-1 lg:pb-0">
                    <span class="hidden shrink-0 text-xs font-medium text-muted-foreground lg:inline">
                      Quick add:
                    </span>
                    <For each={FIELD_PRESETS}>
                      {(preset) => {
                        const added = () =>
                          fields().some((item) => item.key === preset.key);
                        return (
                          <button
                            type="button"
                            disabled={saving() || added()}
                            class={cn(
                              "inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-md border px-2.5 py-1 text-xs transition-colors",
                              added()
                                ? "border-border/60 bg-muted/40 text-muted-foreground/50"
                                : "border-border bg-card text-muted-foreground hover:border-accent/60 hover:bg-accent/10 hover:text-accent",
                            )}
                            onClick={() => addPreset(preset)}
                          >
                            <Plus class="size-3" aria-hidden="true" />
                            {preset.title}
                          </button>
                        );
                      }}
                    </For>
                  </div>
                </div>

                <div class="p-4">
                  <Show
                    when={fields().length > 0}
                    fallback={
                      <div class="rounded-xl border border-dashed border-border px-4 py-10 text-center text-sm text-muted-foreground">
                        No custom fields yet. Pick a preset above or click{" "}
                        <strong class="font-medium text-foreground">
                          Add field
                        </strong>{" "}
                        to start.
                      </div>
                    }
                  >
                    <div class="space-y-3">
                      <For each={fields()} keyed={(item) => item.id}>
                        {(field) => (
                          <SchemaFieldRow
                            field={field()}
                            disabled={saving()}
                            onChange={(patch) => {
                              const id = field().id;
                              updateFields((prev) =>
                                prev.map((item) =>
                                  item.id === id ? { ...item, ...patch } : item,
                                ),
                              );
                            }}
                            onRemove={() => {
                              const id = field().id;
                              updateFields((prev) =>
                                prev.filter((item) => item.id !== id),
                              );
                            }}
                          />
                        )}
                      </For>
                    </div>
                  </Show>
                </div>
              </div>
            </Show>

            <div class="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-background/30 px-4 py-3">
              <button
                type="button"
                role="switch"
                aria-checked={active() ? "true" : "false"}
                disabled={saving()}
                onClick={() => setDraftActive(!active())}
                class="inline-flex items-center gap-2.5 text-xs font-medium text-foreground disabled:opacity-50"
              >
                <span
                  class={cn(
                    "relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors",
                    active()
                      ? "border-accent/40 bg-accent"
                      : "border-border bg-muted",
                  )}
                >
                  <span
                    class={cn(
                      "inline-block size-3.5 rounded-full bg-white shadow-xs transition-transform",
                      active() ? "translate-x-4" : "translate-x-0.5",
                    )}
                  />
                </span>
                <span>{active() ? "Schema active" : "Schema inactive"}</span>
              </button>
              <div class="flex items-center gap-2">
                <Show when={isDirty()}>
                  <Button
                    type="button"
                    size="sm"
                    variant="ghost"
                    disabled={saving()}
                    onClick={() => {
                      setDraftFields(undefined);
                      setDraftActive(undefined);
                      setRawJson(undefined);
                      setJsonError("");
                    }}
                  >
                    Discard
                  </Button>
                </Show>
                <Button
                  type="button"
                  size="sm"
                  disabled={saving() || !isDirty()}
                  onClick={() => void save()}
                >
                  <Save class="size-4" aria-hidden="true" />
                  {saving() ? "Saving…" : "Save schema"}
                </Button>
              </div>
            </div>
          </div>
        )}
        </Panel>
      </Show>
    </section>
  );
}
