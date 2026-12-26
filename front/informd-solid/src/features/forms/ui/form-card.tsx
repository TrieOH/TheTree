import type { JSX } from "@solidjs/web";
import { dynamic } from "@solidjs/web";
import { Link, useNavigate } from "@tanstack/solid-router";
import { FormStatus } from "@trieoh/informd-api/schemas";
import type { DropdownMenuItem } from "@trieoh/ui-solid";
import { Button, ContextMenu, DropdownMenu, cn, toast } from "@trieoh/ui-solid";
import Archive from "~icons/lucide/archive";
import ClipboardCheck from "~icons/lucide/clipboard-check";
import Copy from "~icons/lucide/copy";
import Ellipsis from "~icons/lucide/ellipsis";
import ExternalLink from "~icons/lucide/external-link";
import FileText from "~icons/lucide/file-text";
import LayoutList from "~icons/lucide/layout-list";
import User2 from "~icons/lucide/user-round";
import { timeAgo } from "@/shared/lib/helpers/date-utils";
import type { FormI, FormStatusI } from "../model";

type IconComponent = (props: { class?: string; "stroke-width"?: number }) => JSX.Element;

interface StatusMeta {
  /** Tailwind bg class for the card header area */
  headerBg: string;
  /** Tailwind bg class for the icon circle */
  iconBg: string;
  /** Tailwind text-color class for the icon */
  iconColor: string;
  /** Icon component */
  Icon: IconComponent;
  /** Badge bg + text classes */
  badgeCn: string;
  /** Human-readable label */
  label: string;
}

const STATUS_META: Record<FormStatusI, StatusMeta> = {
  [FormStatus.open]: {
    headerBg: "bg-blue-50 dark:bg-blue-950/40",
    iconBg: "bg-blue-100 dark:bg-blue-900/60",
    iconColor: "text-blue-600 dark:text-blue-400",
    Icon: LayoutList,
    badgeCn: "bg-green-100 text-green-800 dark:bg-green-900/50 dark:text-green-300",
    label: "Open",
  },
  [FormStatus.draft]: {
    headerBg: "bg-muted/60",
    iconBg: "bg-muted",
    iconColor: "text-muted-foreground",
    Icon: FileText,
    badgeCn: "bg-secondary text-secondary-foreground",
    label: "Draft",
  },
  [FormStatus.closed]: {
    headerBg: "bg-red-50 dark:bg-red-950/40",
    iconBg: "bg-red-100 dark:bg-red-900/60",
    iconColor: "text-red-600 dark:text-red-400",
    Icon: ClipboardCheck,
    badgeCn: "bg-red-100 text-red-800 dark:bg-red-900/50 dark:text-red-300",
    label: "Closed",
  },
  [FormStatus.archived]: {
    headerBg: "bg-amber-50 dark:bg-amber-950/40",
    iconBg: "bg-amber-100 dark:bg-amber-900/60",
    iconColor: "text-amber-600 dark:text-amber-400",
    Icon: Archive,
    badgeCn: "bg-amber-100 text-amber-800 dark:bg-amber-900/50 dark:text-amber-300",
    label: "Archived",
  },
};

function StatusBadge(props: { status: FormStatusI }) {
  return (
    <span
      class={cn(
        "ml-auto shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium leading-none",
        STATUS_META[props.status].badgeCn,
      )}
    >
      {STATUS_META[props.status].label}
    </span>
  );
}

interface FormCardProps {
  data: FormI;
}

export function FormCard(props: FormCardProps) {
  const navigate = useNavigate();
  const meta = () => STATUS_META[props.data.status];
  const Icon = dynamic(() => meta().Icon);
  const isNamespaceForm = () => Boolean(props.data.namespace_id);
  const namespaceSearch = () => ({ namespaceID: props.data.namespace_id || undefined });

  // One item list for both the "..." dropdown and the right-click menu.
  const items = (): DropdownMenuItem[] => {
    const data = props.data;
    const openItems: DropdownMenuItem[] =
      data.status === FormStatus.open
        ? [
            {
              id: "copy-link",
              label: "Copy Link",
              icon: <Copy class="size-4" />,
              onSelect: () => {
                const query = data.namespace_id ? `?namespace_id=${data.namespace_id}` : "";
                void navigator.clipboard.writeText(
                  `${window.location.origin}/view/${data.id}${query}`,
                );
                toast.success("Link copied to clipboard");
              },
            },
            {
              id: "view-form",
              label: "View Form",
              icon: <ExternalLink class="size-4" />,
              onSelect: () =>
                void navigate({
                  to: "/view/$formID",
                  params: { formID: data.id },
                  search: { namespace_id: data.namespace_id || undefined },
                }),
            },
            { id: "sep-open", separator: true },
          ]
        : [];

    return [
      ...openItems,
      {
        id: "steps",
        label: "View Steps",
        icon: <ExternalLink class="size-4" />,
        onSelect: () =>
          void navigate({
            to: "/admin/form/$formID",
            params: { formID: data.id },
            search: namespaceSearch(),
          }),
      },
      {
        id: "submissions",
        label: "View Submissions",
        icon: <ClipboardCheck class="size-4" />,
        onSelect: () =>
          void navigate({
            to: "/admin/form/$formID/submissions",
            params: { formID: data.id },
            search: namespaceSearch(),
          }),
      },
      { id: "sep-members", separator: true },
      {
        id: "members",
        label: "View Members",
        icon: <User2 class="size-4" />,
        onSelect: () =>
          void navigate({
            to: "/admin/form/$formID/members",
            params: { formID: data.id },
            search: namespaceSearch(),
          }),
      },
    ];
  };

  return (
    <ContextMenu
      items={items()}
      ariaLabel={`${props.data.title} actions`}
      width={192}
      class="group relative w-72 max-w-full"
    >
      <Link
        class={cn(
          "relative flex w-full flex-col overflow-hidden rounded-sm",
          "bg-card ring-1 ring-foreground/10 shadow-xs",
          "cursor-pointer select-none",
          "transition-all duration-150",
          "hover:ring-primary hover:shadow-primary/20 hover:shadow-md",
        )}
        to="/admin/form/$formID"
        params={{ formID: props.data.id }}
        search={namespaceSearch()}
      >
        <div class={cn("flex h-32 items-center justify-center relative", meta().headerBg)}>
          <span
            class={cn(
              "rounded-full px-1.5 py-0.5 text-[10px] font-semibold",
              "absolute left-2.5 top-2.5 uppercase tracking-wider",
              isNamespaceForm()
                ? "bg-amber-100 text-amber-800 dark:bg-amber-900/60 dark:text-amber-200"
                : "bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-200",
            )}
          >
            {isNamespaceForm() ? "Namespace" : "Personal"}
          </span>
          <div class={cn("flex size-12 items-center justify-center rounded-full", meta().iconBg)}>
            <Icon
              class={cn("size-6", meta().iconColor)}
              stroke-width={1.5}
            />
          </div>
        </div>

        <div class="border-t border-foreground/10 px-3 py-2.5">
          <p class="truncate text-sm font-medium leading-snug">{props.data.title}</p>
          <div class="mt-1.5 flex items-center gap-1 text-xs text-muted-foreground">
            <span>{timeAgo(props.data.updated_at)}</span>
            <StatusBadge status={props.data.status} />
          </div>
        </div>
      </Link>

      {/* Sibling of the link (not inside it) so opening the menu never navigates. */}
      <div class="absolute right-1.5 top-1.5">
        <DropdownMenu
          items={items()}
          ariaLabel={`${props.data.title} actions`}
          align="end"
          width={192}
          trigger={(trigger) => (
            <Button
              {...trigger}
              variant="ghost"
              size="icon"
              aria-label="Form actions"
              class={cn(
                "size-7 rounded-sm",
                "text-foreground/50 hover:text-foreground",
                "transition-opacity duration-150",
                "cursor-pointer opacity-100 sm:opacity-0 sm:group-hover:opacity-100 focus-visible:opacity-100",
              )}
            >
              <Ellipsis class="size-4" />
            </Button>
          )}
        />
      </div>
    </ContextMenu>
  );
}
