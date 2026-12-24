import { artwork } from "@/features/profiles/model/artwork";
import { PaginatedContainer } from "@trieoh/ui-solid";

import {
  Contour,
  NewEntryCard,
  renderEntryCard,
  slug,
  type Entry,
} from "./DirectoryCard";
import { Show, createMemo, createSignal, For, untrack } from "solid-js";
import Building from "~icons/lucide/building-2";
import Layers from "~icons/lucide/layers";
import { DirectoryEmptyState } from "./DirectoryEmptyState";

import { CreateProjectDialog } from "@/features/projects/ui/CreateProjectDialog";
import { CreateOrganizationDialog } from "@/features/organizations/ui/CreateOrganizationDialog";

type DirectoryProps = {
  kind: "organization" | "project";
  organizationId?: string;
};
import type { QueryObserverResult } from "@tanstack/query-core";
import { Panel } from "../shell/Panel";

export function DirectoryPage<T extends Entry>(props: {
  kind: DirectoryProps["kind"];
  query: () => QueryObserverResult<T[], Error>;
  reload?: () => void;
}) {
  const orgs = () => props.kind === "organization";
  const pattern = createMemo(() => artwork(props.kind));
  return (
    <>
      <header
        class="ix-org-header relative isolate overflow-hidden border-b border-border bg-card"
        style={{ "--hue": pattern().hue }}
      >
        <div class="absolute inset-y-0 right-0 -z-10 w-2/3 opacity-70 sm:w-1/2">
          <Contour path={pattern().d} />
        </div>
        <h1 class="mx-auto flex w-full max-w-350 items-center gap-3 px-4 py-4 font-heading text-2xl font-[610] leading-tight tracking-[-0.04em] sm:px-7 sm:py-5 sm:text-[28px] xl:px-10">
          {orgs() ? "Organizations" : "Projects"}
          <Show when={props.query().data}>
            {(items) => (
              <span class="ix-monogram rounded-md border px-2 py-0.5 font-body text-xs font-medium tracking-normal tabular-nums">
                {items().length}
              </span>
            )}
          </Show>
        </h1>
      </header>
      <div class="mx-auto w-full max-w-350 px-4 pt-4 sm:px-7 xl:px-10">
        <Panel query={props.query}>
          {(items) => (
            <Directory
              kind={props.kind}
              items={items()}
              reload={props.reload}
            />
          )}
        </Panel>
      </div>
    </>
  );
}

export function Directory(
  props: DirectoryProps & {
    items: Entry[];
    reload?: () => void;
  },
) {
  const orgs = () => props.kind === "organization";
  const [open, setOpen] = createSignal(false);
  const [query, setQuery] = createSignal("");

  const projectTitle = () =>
    props.organizationId ? "Organization projects" : "Projects";
  const title = () => (orgs() ? "Organizations" : projectTitle());
  const description = () => {
    if (orgs()) return "Group projects and manage access for your team.";
    return props.organizationId
      ? "Create the first project for this organization."
      : "Connect your app to IdentityX with a new project.";
  };
  const create = () => setOpen(true);
  const emptyState = (filtered: boolean) => (
    <DirectoryEmptyState
      icon={
        <Show when={orgs()} fallback={<Layers class="size-6 text-accent" />}>
          <Building class="size-6 text-accent" />
        </Show>
      }
      title={orgs() ? "No organizations yet" : "No projects yet"}
      description={description()}
      plural={orgs() ? "organizations" : "projects"}
      actionLabel={"New " + props.kind}
      create={create}
      clear={filtered ? () => setQuery("") : undefined}
    />
  );
  function onCreated() {
    setQuery("");
    props.reload?.();
  }

  return (
    <section>
      <Show when={props.items.length} fallback={emptyState(false)}>
        <PaginatedContainer<Entry>
          layout="grid"
          minItemWidth="17.5rem"
          gap="4"
          maxRows={(columns) => (columns === 1 ? 6 : 3)}
          reservedGridSlots={1}
          items={props.items}
          locale="en"
          filterValue={query()}
          onFilterChange={setQuery}
          filterPlaceholder={"Search " + title().toLowerCase()}
          filterFields={[
            "name",
            "id",
            slug,
            (entry) => ("domain" in entry ? entry.domain : null),
          ]}
          sortFields={[
            {
              key: "name",
              label: "Name",
              ascLabel: "A to Z",
              descLabel: "Z to A",
            },
            {
              key: "id",
              label: orgs() ? "Username" : "Created",
              ascLabel: orgs() ? "A to Z" : "Oldest first",
              descLabel: orgs() ? "Z to A" : "Newest first",
              comparator: (a, b) =>
                "created_at" in a && "created_at" in b
                  ? Date.parse(a.created_at) - Date.parse(b.created_at)
                  : slug(a).localeCompare(slug(b)),
            },
          ]}
          itemLabel={orgs() ? "organizations" : "projects"}
          renderItems={(entries) => (
            <>
              <NewEntryCard kind={props.kind} onClick={create} />
              <For keyed each={entries}>
                {(item) =>
                  renderEntryCard(
                    item,
                    untrack(() => props.organizationId),
                  )
                }
              </For>
            </>
          )}
          emptyState={emptyState(true)}
        />
      </Show>
      <Show when={open()}>
        <Show
          when={orgs()}
          fallback={
            <CreateProjectDialog
              organizationId={props.organizationId}
              close={() => setOpen(false)}
              created={onCreated}
            />
          }
        >
          <CreateOrganizationDialog
            close={() => setOpen(false)}
            created={onCreated}
          />
        </Show>
      </Show>
    </section>
  );
}
