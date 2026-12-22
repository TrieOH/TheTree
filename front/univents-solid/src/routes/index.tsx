import { createFileRoute, redirect } from "@tanstack/solid-router";
import { Schema, createSchema } from "@/shared/lib/effect-schema";
import { PublicHeader } from "@/widgets/landing/ui/PublicHeader";
import { allPublicEventsQueryOptions } from "@/features/events/api";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";
import { HomeHero } from "@/widgets/landing/ui/HomeHero";
import { HomeInfo } from "@/widgets/landing/ui/HomeInfo";

// `?as=host` was the old organizer toggle; links that still carry it land on
// the organizer page instead of a dead parameter.
const searchSchema = createSchema(
  Schema.Struct({
    as: Schema.optional(Schema.Literals(["guest", "host"])),
  }),
);

export const Route = createFileRoute("/")({
  staticData: { publicFooter: true },
  head: () => ({ meta: [{ title: import.meta.env.VITE_APP_TITLE || "Univents" }] }),
  validateSearch: (search) => searchSchema.parse(search),
  beforeLoad: ({ search }) => {
    if (search.as === "host")
      throw redirect({ to: "/organizar", replace: true });
  },
  loader: () => warmQuery(appQueryClient, allPublicEventsQueryOptions()),
  component: HomePage,
});

function HomePage() {
  return (
    <div class="relative min-h-screen overflow-x-hidden bg-background pb-20 text-foreground antialiased md:pb-0">
      <div class="mx-auto max-w-6xl px-4 sm:px-6 lg:px-8">
        <PublicHeader />
        <HomeHero />
      </div>
      <div class="mx-auto max-w-6xl px-4 pt-6 sm:px-6 lg:px-8">
        <HomeInfo />
      </div>
    </div>
  );
}
