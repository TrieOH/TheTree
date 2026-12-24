import { createFileRoute } from "@tanstack/solid-router";
import { PublicProfile } from "@/features/profiles/ui/PublicProfile";
export const Route = createFileRoute("/user/$handle")({ component: Page });
function Page() {
  const params = Route.useParams();
  return <PublicProfile organization={false} handle={params().handle} />;
}
