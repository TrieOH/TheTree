import { ThemeToggle } from "@/shared/ui/ThemeToggle";
import { createFileRoute, Outlet } from "@tanstack/solid-router";
import { AuthUIProvider } from "@trieoh/identityx-sdk-ts-solid";
import { safeDestination } from "@/features/auth/model/returnTo";
import { createSchema, Schema } from "@trieoh/front-core-solid/effect-schema";

const authSearchSchema = createSchema(
  Schema.Struct({
    redirect: Schema.optional(Schema.String),
    view: Schema.optional(Schema.Literals(["signin", "signup"])),
  }),
);

export const Route = createFileRoute("/auth")({
  head: () => ({ meta: [{ title: `Sign in - ${import.meta.env.VITE_APP_TITLE || "IdentityX"}` }] }),
  validateSearch: (
    search,
  ): { redirect?: string; view?: "signin" | "signup" } => {
    const parsed = authSearchSchema.safeParse(search);
    if (!parsed.success) return {};
    return {
      redirect: safeDestination(parsed.data.redirect),
      view: parsed.data.view,
    };
  },
  component: AuthPage,
});

function AuthPage() {
  return (
    <main
      id="main-content"
      lang="en"
      class="ix relative isolate bg-background font-body text-base tracking-[-0.018em] text-foreground"
    >
      <div class="absolute top-4 right-4 z-20">
        <ThemeToggle label="Toggle color theme" />
      </div>
      <AuthUIProvider locale="en">
        <Outlet />
      </AuthUIProvider>
    </main>
  );
}
