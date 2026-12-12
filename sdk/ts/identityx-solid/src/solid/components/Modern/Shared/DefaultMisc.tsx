import type { ParentProps } from "solid-js";

export interface DividerProps {
  label?: string;
}
export function DefaultDivider(props: DividerProps) {
  return (
    <div class="flex items-center gap-3 py-1">
      <div class="flex-1 h-px bg-border" />
      <span class="text-xs font-medium text-muted-foreground uppercase tracking-widest select-none">
        {props.label}
      </span>
      <div class="flex-1 h-px bg-border" />
    </div>
  );
}

export interface LinkButtonProps extends ParentProps {
  onClick?: () => void;
  /** `muted` is the quiet variant used for "back" links. */
  tone?: "primary" | "muted";
  class?: string;
}
export function DefaultLinkButton(props: LinkButtonProps) {
  return (
    <button
      type="button"
      onClick={props.onClick}
      class={`text-sm font-medium transition-colors hover:underline ${
        props.tone === "muted" ? "text-muted-foreground hover:text-primary" : "text-primary"
      } ${props.class ?? ""}`}
    >
      {props.children}
    </button>
  );
}

export interface NoticeProps extends ParentProps {
  tone?: "success" | "error" | "info";
  class?: string;
}
export function DefaultNotice(props: NoticeProps) {
  return (
    <div
      role={props.tone === "error" ? "alert" : "status"}
      class={`p-4 rounded-md text-sm text-center ${
        props.tone === "error" ? "bg-destructive/10 text-destructive" : "bg-primary/10 text-primary"
      } ${props.class ?? ""}`}
    >
      {props.children}
    </div>
  );
}

export interface HeadingProps {
  title: string;
  subtitle: string;
  compact: boolean;
}

export function DefaultHeading(props: HeadingProps) {
  return (
    <div class={props.compact ? "text-center mb-4" : "text-center mb-6"}>
      <h1 class={props.compact ? "font-heading text-2xl font-semibold tracking-tight mb-1" : "font-heading text-3xl font-bold tracking-tight mb-2"}>
        {props.title}
      </h1>
      <p class="text-muted-foreground text-sm">{props.subtitle}</p>
    </div>
  );
}

export interface EmailSummaryProps {
  email: string;
  onEdit: () => void;
}

export interface DataViewProps {
  data: unknown;
}

export function DefaultDataView(props: DataViewProps) {
  return (
    <pre class="max-h-96 overflow-auto rounded bg-muted p-4 text-xs">
      {JSON.stringify(props.data, null, 2)}
    </pre>
  );
}
