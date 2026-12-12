import { Card, cn } from "@trieoh/ui-solid/auth";
import { createComponent } from "solid-js";
import {
  DefaultDivider,
  DefaultDataView,
  type DataViewProps,
  DefaultHeading,
  type HeadingProps,
  type EmailSummaryProps,
  DefaultLinkButton,
  DefaultNotice,
  type DividerProps,
  type LinkButtonProps,
  type NoticeProps,
} from "./DefaultMisc";
import { authField } from "./fieldStyle";
import { useAuthUI } from "./ui";

export type {
  DataViewProps,
  HeadingProps,
  EmailSummaryProps,
  DividerProps,
  LinkButtonProps,
  NoticeProps,
};

export function Divider(props: DividerProps) {
  const ui = useAuthUI();
  return createComponent(ui.components.Divider ?? DefaultDivider, props);
}
export function LinkButton(props: LinkButtonProps) {
  const ui = useAuthUI();
  return createComponent(ui.components.LinkButton ?? DefaultLinkButton, props);
}
export function Notice(props: NoticeProps) {
  const ui = useAuthUI();
  return createComponent(ui.components.Notice ?? DefaultNotice, props);
}

export function Heading(props: HeadingProps) {
  return createComponent(
    useAuthUI().components.Heading ?? DefaultHeading,
    props,
  );
}

export function DefaultEmailSummary(props: EmailSummaryProps) {
  const ui = useAuthUI();
  return (
    <Card
      shape={authField.shape}
      class={cn(authField.class, "flex items-center justify-between gap-2 px-3 text-sm")}
    >
      <span class="truncate text-muted-foreground">{props.email}</span>
      <LinkButton onClick={props.onEdit} class="shrink-0 text-xs">
        {ui.text.edit}
      </LinkButton>
    </Card>
  );
}

export function EmailSummary(props: EmailSummaryProps) {
  return createComponent(
    useAuthUI().components.EmailSummary ?? DefaultEmailSummary,
    props,
  );
}

export function DataView(props: DataViewProps) {
  return createComponent(
    useAuthUI().components.DataView ?? DefaultDataView,
    props,
  );
}
