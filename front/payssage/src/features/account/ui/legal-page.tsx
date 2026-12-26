import {
  type LegalKind,
  legalLabel,
  useLegalDocument,
} from "@trieoh/front-core-react";
import { EmptyState } from "@trieoh/ui-react";
import { env } from "#/env";
import { accountRequest } from "#/integrations/auth/adapter";
import { Markdown } from "#/shared/ui/markdown";
import { Button } from "#/shared/ui/shadcn/button";
import { Skeleton } from "#/shared/ui/shadcn/skeleton";

export function LegalPage({ kind }: { kind: LegalKind }) {
  const { data, isPending, isError, refetch } = useLegalDocument(
    accountRequest,
    env.VITE_TRIEOH_AUTH_PROJECT_ID,
    kind,
  );
  return (
    <main className="mx-auto max-w-3xl space-y-6 px-4 py-8 sm:px-8 sm:py-12">
      <header className="space-y-2">
        <h1 className="font-heading text-3xl font-semibold tracking-tight">
          {legalLabel(kind)}
        </h1>
        {data && (
          <p className="text-sm tabular-nums text-muted-foreground">
            Version {data.version}
          </p>
        )}
      </header>
      {isPending && (
        <div role="status" className="space-y-3">
          <span className="sr-only">Loading document…</span>
          <Skeleton className="h-6 w-1/3" />
          <Skeleton className="h-4 w-full" />
          <Skeleton className="h-4 w-3/4" />
        </div>
      )}
      {isError && (
        <EmptyState
          title="Could not load the document"
          description="Check your connection and try again."
          action={
            <Button variant="outline" onClick={() => void refetch()}>
              Try again
            </Button>
          }
        />
      )}
      {data === null && <EmptyState title="Not published yet" />}
      {data && <Markdown source={data.content} />}
    </main>
  );
}
