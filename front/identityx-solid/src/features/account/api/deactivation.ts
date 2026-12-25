import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { useQuery } from "@trieoh/front-core-solid";
import { postDeactivate } from "@trieoh/identityx-api";
import { toast } from "@trieoh/ui-solid";
import { createMemo } from "solid-js";
import { organizationsQueryOptions } from "@/features/organizations/api";
import { projectsQueryOptions } from "@/features/projects/api";
import { signedOut } from "./session";

export function useDeactivation() {
  const { auth } = useAuth();
  const projects = useQuery(() => projectsQueryOptions());
  const organizations = useQuery(() => organizationsQueryOptions());
  const personal = createMemo(() =>
    projects().data?.filter(
      (p) => p.owner_id === auth.profile()?.id && !p.organization_id,
    ),
  );
  /** Deactivation is blocked while the user still owns an organization. */
  const ownsOrganization = () =>
    organizations().data?.some((org) => org.role === "owner");
  const ready = () => Boolean(organizations().data && personal());
  const failed = () => projects().isError || organizations().isError;
  const error = () => projects().error ?? organizations().error;
  function retry() {
    if (projects().isError) void projects().refetch();
    if (organizations().isError) void organizations().refetch();
  }

  /** Submits the retyped names of every personal project, in order. */
  async function deactivate(data: FormData) {
    const owned = personal();
    if (!owned) return;
    const names = owned.map((project) => String(data.get(project.id)));
    if (owned.some((project, i) => project.name !== names[i])) {
      toast.error("Enter every project name exactly.");
      return;
    }
    if (!confirm("Deactivate your account now?")) return;
    await postDeactivate({ confirm_project_names: names });
    signedOut();
  }

  return { personal, ownsOrganization, ready, failed, error, retry, deactivate };
}
