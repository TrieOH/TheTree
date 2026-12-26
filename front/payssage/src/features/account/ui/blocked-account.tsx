import {
  blockText,
  type IdentityProblem,
} from "@trieoh/front-core/auth/bff/client";
import { Button } from "#/shared/ui/shadcn/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "#/shared/ui/shadcn/card";
import { TextLink } from "#/shared/ui/text-link";
import { AccountActions } from "./account-actions";

export function BlockedAccount({
  problem,
  onLeave,
}: {
  problem: IdentityProblem;
  onLeave: () => void;
}) {
  const text = blockText(problem, "en");
  return (
    <main className="flex min-h-screen items-center justify-center px-4 py-10">
      <Card className="w-full max-w-md">
        <CardHeader>
          <CardTitle className="font-heading text-2xl font-semibold tracking-tight">
            <h1>{text.title}</h1>
          </CardTitle>
          <CardDescription>{text.description}</CardDescription>
        </CardHeader>
        {(problem.reason ||
          problem.contact_email ||
          problem.data_access_token) && (
          <CardContent className="space-y-5">
            {problem.reason && (
              <p className="wrap-anywhere rounded-md bg-muted p-4">
                {problem.reason}
              </p>
            )}
            {problem.contact_email && (
              <p>
                For appeals, a data copy or deletion, contact{" "}
                <TextLink
                  href={`mailto:${problem.contact_email}`}
                  className="wrap-anywhere"
                >
                  {problem.contact_email}
                </TextLink>
              </p>
            )}
            {problem.data_access_token && (
              <AccountActions token={problem.data_access_token} />
            )}
          </CardContent>
        )}
        <CardFooter>
          <Button className="w-full" onClick={onLeave}>
            Back to sign in
          </Button>
        </CardFooter>
      </Card>
    </main>
  );
}
