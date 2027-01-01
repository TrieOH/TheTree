import { useNavigate } from "@tanstack/solid-router";
import { useMutation } from "@trieoh/front-core-solid";
import { FormStatus } from "@trieoh/informd-api/schemas";
import { Button, cn, toast } from "@trieoh/ui-solid";
import { createSignal, Show } from "solid-js";
import Archive from "~icons/lucide/archive";
import Copy from "~icons/lucide/copy";
import ExternalLink from "~icons/lucide/external-link";
import Play from "~icons/lucide/play";
import StopCircle from "~icons/lucide/circle-stop";
import {
  archiveFormFn,
  closeFormFn,
  openFormFn,
  publishFormFn,
} from "@/features/forms/api";
import type { FormI } from "@/features/forms/model";
import { errorMessage } from "@/shared/lib/query-client";
import { ConfirmModal } from "@/widgets/modal/modal";

export interface FormAdminHeaderProps {
  title: string;
  description: string;
  form: FormI;
  namespaceID?: string;
  responseCount: number;
  onUpdate: (updatedForm: FormI) => void;
}

const statusConfig = {
  [FormStatus.open]: { label: "Open", color: "bg-green-500" },
  [FormStatus.draft]: { label: "Draft", color: "bg-slate-400" },
  [FormStatus.closed]: { label: "Closed", color: "bg-red-500" },
  [FormStatus.archived]: { label: "Archived", color: "bg-amber-500" },
};

const actionClass =
  "h-8 rounded-sm text-[10px] font-bold uppercase tracking-wider";

export default function FormAdminHeader(props: FormAdminHeaderProps) {
  const navigate = useNavigate();
  const [isArchiveModalOpen, setIsArchiveModalOpen] = createSignal(false);

  const currentStatus = () => statusConfig[props.form.status];

  const statusMutation = (
    run: (formId: string) => Promise<FormI>,
    success: string,
    failure: string,
    after?: () => void,
  ) =>
    useMutation<FormI, unknown, void>({
      mutationFn: () => run(props.form.id),
      onSuccess: (form) => {
        props.onUpdate(form);
        toast.success(success);
        after?.();
      },
      onError: (error) => toast.error(errorMessage(error, failure)),
    });

  const openForm = statusMutation(
    openFormFn,
    "Form opened successfully",
    "Failed to open form",
  );
  const closeForm = statusMutation(
    closeFormFn,
    "Form closed successfully",
    "Failed to close form",
  );
  const archiveForm = statusMutation(
    archiveFormFn,
    "Form archived successfully",
    "Failed to archive form",
    () => setIsArchiveModalOpen(false),
  );
  const publishForm = statusMutation(
    publishFormFn,
    "Version published",
    "Failed to publish version",
  );

  const isPending = () =>
    openForm.result().isPending ||
    closeForm.result().isPending ||
    archiveForm.result().isPending ||
    publishForm.result().isPending;

  // Failures are already reported by onError.
  const run = (mutation: { mutateAsync: (v: void) => Promise<unknown> }) =>
    void mutation.mutateAsync().catch(() => undefined);

  const copyLink = () => {
    const query = props.namespaceID ? `?namespace_id=${props.namespaceID}` : "";
    void navigator.clipboard.writeText(
      `${window.location.origin}/view/${props.form.id}${query}`,
    );
    toast.success("Link copied to clipboard");
  };

  return (
    <div class="flex flex-col gap-4 w-full">
      <div class="flex flex-col gap-0.5">
        <h1 class="text-lg font-semibold tracking-tight wrap-break-word">
          {props.title}
        </h1>
        <p class="text-sm text-muted-foreground">{props.description}</p>
      </div>

      <div class="flex flex-wrap items-center gap-x-6 gap-y-4">
        {/* Status Badge Group */}
        <div class="flex items-center gap-2 pr-6 border-r border-border/60 last:border-r-0">
          <span class="text-[10px] font-bold text-muted-foreground uppercase tracking-widest">
            Status
          </span>
          <div class="flex items-center gap-1.5 px-2 py-1 bg-secondary/40 rounded-sm border border-border/40">
            <div class={cn("size-1.5 rounded-full", currentStatus().color)} />
            <span class="text-[10px] font-bold uppercase tracking-widest">
              {currentStatus().label}
            </span>
          </div>
        </div>

        {/* Action Buttons */}
        <div class="flex flex-wrap items-center gap-2">
          <Show when={props.form.status === FormStatus.draft}>
            <Button
              size="sm"
              onClick={() => run(publishForm)}
              disabled={isPending()}
              class={actionClass}
            >
              <Play class="mr-1.5 size-3" />
              Publish
            </Button>
          </Show>

          <Show when={props.form.status === FormStatus.open}>
            <Button
              size="sm"
              variant="outline"
              class={actionClass}
              onClick={copyLink}
            >
              <Copy class="mr-1.5 size-3" />
              Copy Link
            </Button>
            <Button
              size="sm"
              variant="outline"
              class={actionClass}
              onClick={() =>
                void navigate({
                  to: "/view/$formID",
                  params: { formID: props.form.id },
                  search: { namespace_id: props.namespaceID || undefined },
                })
              }
            >
              <ExternalLink class="mr-1.5 size-3" />
              View Form
            </Button>
            <Button
              size="sm"
              variant="outline"
              onClick={() => run(publishForm)}
              disabled={isPending()}
              class={actionClass}
            >
              Publish update
            </Button>
            <Button
              size="sm"
              variant="destructive"
              onClick={() => run(closeForm)}
              disabled={isPending()}
              class={actionClass}
            >
              <StopCircle class="mr-1.5 size-3" />
              Close
            </Button>
          </Show>

          <Show when={props.form.status === FormStatus.closed}>
            <Button
              size="sm"
              onClick={() => run(openForm)}
              disabled={isPending()}
              class={actionClass}
            >
              <Play class="mr-1.5 size-3" /> Reopen
            </Button>
            <Button
              size="sm"
              variant="outline"
              onClick={() => setIsArchiveModalOpen(true)}
              disabled={isPending()}
              class={actionClass}
            >
              <Archive class="mr-1.5 size-3" />
              Archive
            </Button>
          </Show>
        </div>
      </div>

      <ConfirmModal
        isOpen={isArchiveModalOpen()}
        onClose={() => setIsArchiveModalOpen(false)}
        onConfirm={() => run(archiveForm)}
        title="Archive Form"
        description="Are you sure you want to archive this form? This action cannot be undone and the form will no longer be accessible for responses."
        confirmText="Archive"
        variant="destructive"
        isLoading={archiveForm.result().isPending}
      />
    </div>
  );
}
