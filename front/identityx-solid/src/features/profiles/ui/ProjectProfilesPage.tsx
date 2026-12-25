import { parseSchemaJson } from "../model/schema-json";
import { OutdatedProfiles } from "./OutdatedProfiles";
import { upsertProjectProfileSchema } from "@trieoh/identityx-api";
import type { ProjectProfileSchema } from "@trieoh/identityx-api/schemas";
import { useQuery } from "@trieoh/front-core-solid";
import {
  Badge,
  Button,
  cn,
  EmptyState,
  Switch,
  toast,
} from "@trieoh/ui-solid";
import { createMemo, createSignal, For, Show } from "solid-js";
import AlertTriangle from "~icons/lucide/alert-triangle";
import Code2 from "~icons/lucide/code-2";
import Plus from "~icons/lucide/plus";
import Save from "~icons/lucide/save";
import SlidersHorizontal from "~icons/lucide/sliders-horizontal";
import { actionError } from "@/features/admin/shell/errors";
import { Panel } from "@/features/admin/shell/Panel";
import { SectionTabs } from "@/features/admin/shell/SectionTabs";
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

type Mode = "builder" | "json" | "outdated";

export function ProjectProfilesPage(props: { projectId: string }) {
  const query = useQuery(() =>
    projectProfileSchemaQueryOptions(props.projectId),
  );
  const [mode, setMode] = createSignal<Mode>("builder");
  const outdatedQuery = useQuery(() => ({
    ...outdatedProjectProfilesQueryOptions(props.projectId),
    enabled: Boolean(query().data),
  }));
  const outdatedCount = () => outdatedQuery().data?.length ?? 0;
  const [draftFields, setDraftFields] = createSignal<SchemaField[]>();
  // The schema the draft fields came from, for what the builder doesn't show.
  const [draftBase, setDraftBase] = createSignal<Record<string, unknown>>();
  const [draftActive, setDraftActive] = createSignal<boolean>();
  const [rawJson, setRawJson] = createSignal<string>();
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

  const schema = createMemo(() => {
    const drafted = draftFields();
    const base = draftBase() ?? serverSchema()?.schema;
    return drafted || !base ? jsonSchemaFromFields(drafted ?? [], base) : base;
  });
  const json = () => rawJson() ?? JSON.stringify(schema(), null, 2);
  const jsonBroken = createMemo(() => {
    const text = rawJson();
    return text !== undefined && !parseSchemaJson(text).valid;
  });

  function updateFields(updater: (prev: SchemaField[]) => SchemaField[]) {
    setDraftFields(updater(fields()));
    setRawJson(undefined);
  }

  function discard() {
    setDraftFields(undefined);
    setDraftBase(undefined);
    setDraftActive(undefined);
    setRawJson(undefined);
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

  function open(next: Mode) {
    const text = rawJson();
    if (next === "builder" && text !== undefined) {
      const parsed = parseSchemaJson(text);
      if (!parsed.valid) {
        toast.error("Fix the JSON before opening the builder.");
        return;
      }
      setDraftBase(parsed.value);
      updateFields(() => fieldsFromJsonSchema(parsed.value));
    }
    setMode(next);
  }

  function schemaForSave() {
    const text = rawJson();
    if (text !== undefined) {
      const parsed = parseSchemaJson(text);
      return parsed.valid ? parsed.value : undefined;
    }
    const keys = fields().map((field) => field.key.trim());
    if (keys.some((key) => !key)) {
      toast.error("Every field needs a key.");
      return;
    }
    const repeated = keys.find((key, index) => keys.indexOf(key) !== index);
    if (repeated) {
      toast.error(`Two fields have the key “${repeated}”.`);
      return;
    }
    return schema();
  }

  async function save() {
    if (saving()) return;
    const schemaPayload = schemaForSave();
    if (!schemaPayload) return;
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
      discard();
      toast.success("Profile schema saved.");
    } catch (err) {
      toast.error(
        actionError(err, "Could not save profile schema. Please try again.", {
          404: "Not found, or you no longer have access.",
          403: "You don’t have permission to update the profile schema.",
        }),
      );
    } finally {
      setSaving(false);
    }
  }

  return (
    <section class="space-y-4">
      <div class="sticky top-15 z-10 -mx-4 flex flex-wrap items-center justify-between gap-3 border-b border-border/40 bg-background/95 px-4 py-2.5 sm:-mx-7 sm:px-7 xl:-mx-10 xl:px-10">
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

        <SectionTabs<Mode>
          ariaLabel="Profile schema"
          value={mode()}
          onChange={open}
          items={[
            { id: "builder", label: "Builder", icon: SlidersHorizontal },
            { id: "json", label: "JSON", icon: Code2 },
            ...(serverSchema()
              ? [
                  {
                    id: "outdated" as const,
                    label: "Outdated",
                    icon: AlertTriangle,
                    count: outdatedCount() || undefined,
                  },
                ]
              : []),
          ]}
        />
      </div>

      <Show
        when={mode() !== "outdated"}
        fallback={
          <Show when={serverSchema()}>
            {(schema) => (
              <Panel query={outdatedQuery} what="outdated profiles">
                {(profiles) => (
                  <OutdatedProfiles
                    projectId={props.projectId}
                    profiles={profiles()}
                    version={schema().version}
                  />
                )}
              </Panel>
            )}
          </Show>
        }
      >
        <Panel query={query} what="the profile schema">
          {() => (
            <div class="overflow-hidden rounded-xl border border-border bg-card">
              <Show
                when={mode() === "builder"}
                fallback={
                  <JsonEditor
                    disabled={saving()}
                    value={json()}
                    onInput={setRawJson}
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
                        <EmptyState
                          variant="inline"
                          title="No custom fields yet"
                          description="Pick a preset above or click “Add field” to start."
                        />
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
                                    item.id === id
                                      ? { ...item, ...patch }
                                      : item,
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
                <label class="inline-flex cursor-pointer items-center gap-2.5 text-xs font-medium has-disabled:cursor-not-allowed">
                  <Switch
                    checked={active()}
                    disabled={saving()}
                    onChange={setDraftActive}
                  />
                  {active() ? "Schema active" : "Schema inactive"}
                </label>
                <div class="flex items-center gap-2">
                  <Show when={isDirty()}>
                    <Button
                      type="button"
                      size="sm"
                      variant="ghost"
                      disabled={saving()}
                      onClick={discard}
                    >
                      Discard
                    </Button>
                  </Show>
                  <Button
                    type="button"
                    size="sm"
                    disabled={saving() || !isDirty() || jsonBroken()}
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
