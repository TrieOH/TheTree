import { Button, EmptyState, PaginatedContainer } from "@trieoh/ui-solid";

import {
  artwork,
  Contour,
  NewEntryCard,
  renderEntryCard,
  slug,
  type Entry,
} from "./DirectoryCard";
import { Show, createMemo, createSignal, For } from "solid-js";
import Building from "~icons/lucide/building-2";
import Layers from "~icons/lucide/layers";
import fingerprint from "@/features/home/fingerprint.svg?url";
import Plus from "~icons/lucide/plus";

import { CreateDialog, type DirectoryProps } from "./CreateDialog";
import type { QueryObserverResult } from "@tanstack/query-core";
import { Panel } from "../shell/Panel";

export function DirectoryPage<T extends Entry>(props: {
  kind: DirectoryProps["kind"];
  query: () => QueryObserverResult<T[], Error>;
  reload: () => void;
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
    reload: () => void;
  },
) {
  const orgs = () => props.kind === "organization";
  const [open, setOpen] = createSignal(false);
  const [query, setQuery] = createSignal("");

  const title = () =>
    orgs()
      ? "Organizations"
      : props.organizationId
        ? "Organization projects"
        : "Projects";
  const create = () => setOpen(true);
  return (
    <section>
      <Show
        when={props.items.length}
        fallback={
          <div class="relative isolate overflow-hidden rounded-xl border border-border bg-card">
            <img
              src={fingerprint}
              alt=""
              class="pointer-events-none absolute -right-20 top-1/2 -z-10 w-80 -translate-y-1/2 rotate-12 opacity-15 lg:opacity-45"
            />
            <EmptyState
              variant="plain"
              class="px-5 py-12 sm:py-16 [&_h3]:font-heading"
              glow={false}
              icon={
                orgs() ? (
                  <Building class="size-6 text-accent" />
                ) : (
                  <Layers class="size-6 text-accent" />
                )
              }
              title={orgs() ? "No organizations yet" : "No projects yet"}
              description={
                orgs()
                  ? "Group projects and manage access for your team."
                  : props.organizationId
                    ? "Create the first project for this organization."
                    : "Connect your app to IdentityX with a new project."
              }
              action={
                <Button class="h-10" onClick={create}>
                  <Plus class="size-4" />
                  New {props.kind}
                </Button>
              }
            />
          </div>
        }
      >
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
              key: "created_at",
              label: "Created",
              ascLabel: "Oldest first",
              descLabel: "Newest first",
              comparator: (a, b) =>
                Date.parse(a.created_at) - Date.parse(b.created_at),
            },
          ]}
          itemLabel={orgs() ? "organizations" : "projects"}
          renderItems={(entries) => (
            <>
              <NewEntryCard kind={props.kind} onClick={create} />
              <For keyed each={entries}>
                {renderEntryCard}
              </For>
            </>
          )}
          emptyState={
            <div class="grid grid-cols-[repeat(auto-fill,minmax(min(100%,17.5rem),1fr))] gap-4">
              <NewEntryCard kind={props.kind} onClick={create} />
              <EmptyState
                variant="plain"
                glow={false}
                class="flex items-center justify-center"
                title="No results"
                action={
                  <Button variant="link" onClick={() => setQuery("")}>
                    Clear search
                  </Button>
                }
              />
            </div>
          }
        />
      </Show>
      <Show when={open()}>
        <CreateDialog
          {...props}
          close={() => setOpen(false)}
          created={() => {
            setOpen(false);
            props.reload();
          }}
        />
      </Show>
    </section>
  );
}
