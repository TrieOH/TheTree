import {
  Button,
  Card,
  Callout,
  PageHeader,
  Separator,
  cn,
} from "@trieoh/ui-solid/auth";
import type { ParentProps } from "solid-js";

export interface DividerProps {
  label?: string;
}
export function DefaultDivider(props: DividerProps) {
  return <Separator label={props.label} class="my-1" />;
}

export interface LinkButtonProps extends ParentProps {
  onClick?: () => void;
  /** `muted` is the quiet variant used for "back" links. */
  tone?: "primary" | "muted";
  class?: string;
}
export function DefaultLinkButton(props: LinkButtonProps) {
  return (
    <Button
      variant="link"
      size="sm"
      onClick={props.onClick}
      class={cn(
        "h-auto px-0 py-0 font-[560] text-primary",
        props.tone === "muted" && "text-muted-foreground hover:text-foreground",
        props.class,
      )}
    >
      {props.children}
    </Button>
  );
}

export interface NoticeProps extends ParentProps {
  tone?: "success" | "error" | "info";
  class?: string;
}
export function DefaultNotice(props: NoticeProps) {
  return (
    <div role={props.tone === "error" ? "alert" : "status"}>
      <Callout
        tone={
          props.tone === "error"
            ? "destructive"
            : props.tone === "success"
              ? "success"
              : "info"
        }
        icon={null}
        class={props.class}
      >
        {props.children}
      </Callout>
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
    <PageHeader
      title={props.title}
      description={props.subtitle}
      class={cn(
        "text-center [&>div]:justify-center [&>p]:text-sm",
        props.compact ? "mb-4 [&_h1]:text-2xl" : "mb-6",
      )}
    />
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
    <Card class="max-h-96 overflow-auto p-4 text-xs">
      <pre>{JSON.stringify(props.data, null, 2)}</pre>
    </Card>
  );
}
