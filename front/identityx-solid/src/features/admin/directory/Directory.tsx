import { Button, EmptyState, PaginatedContainer } from "@trieoh/ui-solid";

import {
  NewEntryCard,
  renderEntryCard,
  slug,
  type Entry,
} from "./DirectoryCard";
import { Show, createSignal, For } from "solid-js";
import Building from "~icons/lucide/building-2";
import Layers from "~icons/lucide/layers";
import fingerprint from "@/features/home/fingerprint.svg?url";
import Plus from "~icons/lucide/plus";

import { CreateDialog, type DirectoryProps } from "./CreateDialog";
import { RecordsHeader } from "../shell/Records";
export function Directory(
  props: DirectoryProps & {
    items: Entry[];
    reload: () => void;
    hideHeading?: boolean;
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
          <>
            <Show when={!props.hideHeading}>
              <div class="mb-4">
                <RecordsHeader title={title()} count={0} />
              </div>
            </Show>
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
          </>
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
          renderHeading={
            props.hideHeading
              ? undefined
              : (count) => <RecordsHeader title={title()} count={count} />
          }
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
