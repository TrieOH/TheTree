import { createFileRoute } from "@tanstack/solid-router";
import { PublicProfile } from "@/features/profiles/ui/PublicProfile";
export const Route = createFileRoute("/org/$handle")({ component: Page });
function Page() {
  const params = Route.useParams();
  return <PublicProfile organization={true} handle={params().handle} />;
}
