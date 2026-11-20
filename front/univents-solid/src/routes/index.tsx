import { Link, createFileRoute, redirect } from "@tanstack/solid-router";
import { Schema, createSchema } from "@/shared/lib/effect-schema";
import { buttonVariants } from "@trieoh/ui-solid";
import Logo from "@/shared/ui/Logo";
import { allPublicEventsQueryOptions } from "@/features/events/api";
import { appQueryClient } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";
import { Footer } from "@/widgets/landing/ui/Footer";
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
  head: () => ({ meta: [{ title: "Univents" }] }),
  validateSearch: (search) => searchSchema.parse(search),
  beforeLoad: ({ search }) => {
    if (search.as === "host") throw redirect({ to: "/organizar", replace: true });
  },
  loader: () => warmQuery(appQueryClient, allPublicEventsQueryOptions()),
  component: HomePage,
});

function HomePage() {
  return (
    <div class="relative min-h-screen overflow-x-hidden bg-background pb-20 text-foreground antialiased md:pb-0">
      <div class="mx-auto max-w-6xl px-4 sm:px-6 lg:px-8">
        <header class="flex h-16 items-center justify-between gap-4 pr-10">
          <div class="size-10">
            <Logo home variant="icon" priority imgClassName="object-left" />
          </div>
          <Link
            to="/organizar"
            class={buttonVariants({ variant: "ghost", size: "sm" })}
          >
            Para organizadores
          </Link>
        </header>
        <HomeHero />
      </div>
      <div class="mx-auto max-w-6xl px-4 pt-6 sm:px-6 lg:px-8">
        <HomeInfo />
      </div>
      <Footer />
    </div>
  );
}
