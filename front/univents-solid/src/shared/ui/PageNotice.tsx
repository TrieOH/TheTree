import { StatusPage } from "@trieoh/ui-solid";
import SearchX from "~icons/lucide/search-x";

/** A full-page, centered message for "nothing to show here" outcomes (not found, not available). */
export function PageNotice(props: { title: string; description?: string }) {
  return (
    <StatusPage
      icon={<SearchX />}
      title={props.title}
      description={props.description}
    />
  );
}
