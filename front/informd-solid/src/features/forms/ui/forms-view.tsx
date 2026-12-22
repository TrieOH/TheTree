import { FormStatus } from "@trieoh/informd-api/schemas";
import { Button, PaginatedContainer, cn } from "@trieoh/ui-solid";
import { For, Show, createMemo, createSignal } from "solid-js";
import Plus from "~icons/lucide/plus";
import type { FormCreateI, FormI } from "@/features/forms/model";
import { formCreateSchema } from "@/features/forms/model";
import { FormCard } from "@/features/forms/ui/form-card";
import FormModal from "@/widgets/modal/form-modal";

type StatusFilter = "all" | "active" | "archived";

const STATUS_OPTIONS: { key: StatusFilter; label: string }[] = [
  { key: "active", label: "Active" },
  { key: "archived", label: "Archived" },
  { key: "all", label: "All" },
];

interface FormsViewProps {
  forms: FormI[];
  onCreate: (data: FormCreateI) => void;
  isCreating: boolean;
  title: string;
  description: string;
}

export function FormsView(props: FormsViewProps) {
  const [filter, setFilter] = createSignal("");
  const [statusFilter, setStatusFilter] = createSignal<StatusFilter>("active");
  const [isCreateOpen, setIsCreateOpen] = createSignal(false);

  const visibleForms = createMemo(() =>
    props.forms.filter((form) => {
      if (statusFilter() === "archived") return form.status === FormStatus.archived;
      if (statusFilter() === "active") return form.status !== FormStatus.archived;
      return true;
    }),
  );

  const count = () => visibleForms().length;

  return (
    <div>
      <Show when={props.title || props.description}>
        <div class="mb-6">
          <Show when={props.title}>
            <h1 class="text-lg font-semibold tracking-tight">{props.title}</h1>
          </Show>
          <Show when={props.description}>
            <p class="text-sm text-muted-foreground">
              {count() === 0
                ? `No forms yet ${props.description}`
                : `${count()} form${count() !== 1 ? "s" : ""} ${props.description}`}
            </p>
          </Show>
        </div>
      </Show>

      <PaginatedContainer<FormI>
        locale="en"
        items={visibleForms()}
        layout="grid"
        minItemWidth="14rem"
        gap="6"
        pageSize={10}
        pageResetKey={statusFilter()}
        sortFields={[
          { key: "title", label: "Title" },
          { key: "created_at", label: "Created At" },
          { key: "updated_at", label: "Updated At" },
          {
            key: "namespace_id",
            label: "Scope",
            comparator: (a, b) =>
              Number(Boolean(b.namespace_id)) - Number(Boolean(a.namespace_id)),
          },
        ]}
        filterValue={filter()}
        onFilterChange={setFilter}
        filterFields={["title", "created_at", "updated_at", "status"]}
        filterPlaceholder="Filter by title…"
        itemLabel="forms"
        headerActions={
          <div class="flex flex-wrap items-center gap-2">
            <div class="flex h-9 items-center gap-1 rounded-md border border-border bg-background p-1">
              <For each={STATUS_OPTIONS}>
                {(option) => (
                  <button
                    type="button"
                    aria-pressed={statusFilter() === option.key ? "true" : "false"}
                    onClick={() => setStatusFilter(option.key)}
                    class={cn(
                      "flex h-full items-center rounded-sm px-2.5 text-xs font-medium transition-colors",
                      statusFilter() === option.key
                        ? "bg-primary text-primary-foreground"
                        : "text-muted-foreground hover:bg-muted hover:text-foreground",
                    )}
                  >
                    {option.label}
                  </button>
                )}
              </For>
            </div>

            <Button
              onClick={() => setIsCreateOpen(true)}
              size="icon"
              variant="outline"
              aria-label="Add Form"
              class="h-9 sm:w-auto px-3 rounded-sm"
            >
              <Plus class="size-4" />
              <span class="hidden sm:inline ml-2">Add Form</span>
            </Button>
          </div>
        }
        renderItems={(slice) => <For each={slice}>{(item) => <FormCard data={item} />}</For>}
      />
      <FormModal<FormCreateI>
        title="Create Form"
        description="Give your form a title to identify it."
        buttonTitle="Create Form"
        schema={formCreateSchema}
        formId="create-form-form"
        isOpen={isCreateOpen()}
        onClose={() => setIsCreateOpen(false)}
        onSubmit={(data) => {
          props.onCreate(data);
          setIsCreateOpen(false);
        }}
        fields={[
          {
            name: "title",
            label: "Form Title",
            type: "text",
            placeholder: "e.g. Contact Form",
          },
        ]}
        disabled={props.isCreating}
      />
    </div>
  );
}
