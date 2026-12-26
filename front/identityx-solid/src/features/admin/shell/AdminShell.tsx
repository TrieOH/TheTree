import { useMatches, useParams, useSearch } from "@tanstack/solid-router";
import type { ParentProps } from "solid-js";
import { projectItems } from "@/features/projects/model/navigation";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";
import { Console } from "./Console";

export function AdminShell(props: ParentProps) {
  const params = useParams({ strict: false });
  const search = useSearch({ strict: false });
  const section = useMatches({
    select: (matches) =>
      projectItems.find((item) => matches.some((match) => match.routeId === item.to))?.id,
  });
  const workspace = useConsoleWorkspace(
    () => params().projectID,
    () => params().projectID ? search().org : params().organizationID,
  );

  return (
    <Console {...workspace()} activeId={section() ?? "actors"}>
      {props.children}
    </Console>
  );
}
