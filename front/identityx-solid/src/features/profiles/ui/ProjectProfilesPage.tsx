import { upsertProjectProfileSchema } from "@trieoh/identityx-api";
import type { ProjectProfileSchema } from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import { Badge, Button, cn, CopyButton, toast } from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import CheckCircle2 from "~icons/lucide/check-circle-2";
import ChevronDown from "~icons/lucide/chevron-down";
import Code2 from "~icons/lucide/code-2";
import Plus from "~icons/lucide/plus";
import Save from "~icons/lucide/save";
import SlidersHorizontal from "~icons/lucide/sliders-horizontal";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";
import { Panel } from "@/features/admin/shell/Panel";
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
  const outdatedQuery = useQuery(() => ({
    ...outdatedProjectProfilesQueryOptions(props.projectId),
    enabled: Boolean(query().data),
  }));
  const [outdatedOpen, setOutdatedOpen] = createSignal(false);
  const [mode, setMode] = createSignal<"builder" | "json">("builder");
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

  function switchMode(next: "builder" | "json") {
    if (next === mode()) return;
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
          (status === 403
            ? "You don’t have permission to update the profile schema."
            : "Could not save profile schema. Please try again."),
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <section class="space-y-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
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

        <div class="grid w-full grid-cols-2 rounded-lg border border-border bg-card p-1 sm:inline-flex sm:w-auto">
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
        </div>
      </div>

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

      <Show when={serverSchema()}>
        {(schema) => (
          <div class="overflow-hidden rounded-xl border border-border bg-card">
            <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-3 sm:px-5">
              <div class="flex items-center gap-2">
                <Show
                  when={(outdatedQuery().data?.length ?? 0) > 0}
                  fallback={
                    <CheckCircle2
                      class="size-4 shrink-0 text-success"
                      aria-hidden="true"
                    />
                  }
                >
                  <AlertTriangle
                    class="size-4 shrink-0 text-warning"
                    aria-hidden="true"
                  />
                </Show>
                <div>
                  <h2 class="font-heading text-sm font-semibold tracking-tight">
                    Outdated profiles
                  </h2>
                  <p class="text-xs text-muted-foreground">
                    <Show
                      when={(outdatedQuery().data?.length ?? 0) > 0}
                      fallback={`All actor profiles are up to date with v${schema().version}.`}
                    >
                      {outdatedQuery().data!.length}{" "}
                      {outdatedQuery().data!.length === 1 ? "actor" : "actors"}{" "}
                      on an older schema version.
                    </Show>
                  </p>
                </div>
              </div>
              <Show when={(outdatedQuery().data?.length ?? 0) > 0}>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setOutdatedOpen((v) => !v)}
                >
                  {outdatedOpen() ? "Hide list" : "Show list"}
                  <ChevronDown
                    class={`size-3.5 transition-transform ${outdatedOpen() ? "rotate-180" : ""}`}
                    aria-hidden="true"
                  />
                </Button>
              </Show>
            </div>
            <Show
              when={outdatedOpen() && (outdatedQuery().data?.length ?? 0) > 0}
            >
              <div class="divide-y divide-border border-t border-border text-xs">
                <For each={outdatedQuery().data ?? []}>
                  {(profile) => (
                    <div class="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 sm:px-5">
                      <div class="flex min-w-0 items-center gap-2">
                        <code class="truncate font-mono text-foreground">
                          {profile.actor_id}
                        </code>
                        <CopyButton
                          text={profile.actor_id}
                          label="Copy actor ID"
                          copiedLabel="Copied"
                        />
                      </div>
                      <Badge variant="warning">v{profile.schema_version}</Badge>
                    </div>
                  )}
                </For>
              </div>
            </Show>
          </div>
        )}
      </Show>
    </section>
  );
}
