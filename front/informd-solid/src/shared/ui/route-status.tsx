import { Link } from "@tanstack/solid-router";

/** Shown for any path the route tree doesn't know. */
export function NotFoundPage() {
  return (
    <section class="mx-auto flex min-h-[60vh] max-w-md flex-col items-center justify-center gap-4 px-6 py-16 text-center">
      <h1 class="text-2xl font-semibold tracking-tight">Page not found</h1>
      <p class="text-sm text-muted-foreground">
        The page you are looking for doesn't exist or was moved.
      </p>
      <Link
        to="/admin"
        class="inline-flex h-9 items-center rounded-md border border-border bg-background px-4 text-sm font-medium hover:bg-muted"
      >
        Go to dashboard
      </Link>
    </section>
  );
}
