import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Code, Split, Webhook } from "lucide-react";
import { GlyphField } from "#/shared/ui/glyph-field";
import { PaymentRoutes } from "#/shared/ui/payment-routes";
import { Button } from "#/shared/ui/shadcn/button";
import { Card } from "#/shared/ui/shadcn/card";

export const Route = createFileRoute("/")({
  component: App,
});

const features = [
  {
    icon: Split,
    title: "Split payments",
    description:
      "Pay each seller their share and take your fee from the same payment.",
  },
  {
    icon: Webhook,
    title: "Webhooks",
    description: "Get payment events at your URL, with every delivery logged.",
  },
  {
    icon: Code,
    title: "SDKs",
    description: "Go and TypeScript clients for your backend and front.",
  },
];

const buttonSize =
  "h-auto rounded-lg max-lg:px-4 max-lg:py-2.5 max-lg:text-[13px] lg:px-6.5 lg:py-[15px] lg:text-[17px]";

function App() {
  const { auth } = Route.useRouteContext();
  const navigate = useNavigate();
  const isAuthenticated = auth?.isAuthenticated;

  const goAuth = () => navigate({ to: "/auth" });
  const goAdmin = () => navigate({ to: "/admin" });

  return (
    <main className="relative isolate min-h-screen overflow-hidden font-heading">
      <GlyphField className="pointer-events-none absolute inset-0 -z-10" />

      {/* The fold cuts the balance in half on mobile and the features in
          half on desktop, so there's always something to scroll to.
          Mobile values use max-lg: because the IdentityX SDK injects its own
          utilities after ours, and a plain items-center would beat
          lg:items-start. */}
      <section className="mx-auto max-w-7xl lg:grid lg:h-[calc(100svh-9.75rem)] lg:grid-cols-2 lg:content-center lg:items-start lg:gap-15 lg:px-24">
        <div className="flex flex-col max-lg:h-[calc(100svh-8.5rem)] max-lg:items-center max-lg:justify-center lg:-mt-[3px]">
          <h1 className="font-medium leading-[0.9] max-lg:text-[4rem] max-lg:tracking-[-0.125rem] lg:text-[7.25rem] lg:tracking-[-0.25rem]">
            <span className="text-accent">Pay</span>ssage
          </h1>
          <div className="flex gap-3 max-lg:mt-7 lg:mt-18">
            {isAuthenticated ? (
              <Button
                className={`${buttonSize} bg-accent text-accent-foreground hover:bg-accent/80`}
                onClick={goAdmin}
              >
                Go to dashboard
              </Button>
            ) : (
              <>
                <Button
                  className={`${buttonSize} bg-accent text-accent-foreground hover:bg-accent/80`}
                  onClick={goAuth}
                >
                  Create account
                </Button>
                <Button
                  variant="outline"
                  className={buttonSize}
                  onClick={goAuth}
                >
                  Sign in
                </Button>
              </>
            )}
          </div>
        </div>

        <PaymentRoutes className="max-lg:px-5" />
      </section>

      <section className="mx-auto max-w-7xl max-lg:px-5 max-lg:pt-10 max-lg:pb-16 lg:px-24 lg:pb-22">
        <h2 className="font-medium tracking-tight max-lg:text-[1.625rem] lg:text-[2.125rem]">
          Payments for your apps
        </h2>
        <div className="grid max-lg:mt-5 max-lg:gap-4.5 lg:mt-7 lg:grid-cols-3 lg:gap-7">
          {features.map((feat) => (
            <Card
              key={feat.title}
              className="gap-0 rounded-lg p-5 ring-0 border border-primary shadow-[4px_4px_0_0_var(--color-accent)]"
            >
              <feat.icon className="size-5.5 text-accent" aria-hidden />
              <h3 className="mt-2.5 text-lg font-medium">{feat.title}</h3>
              <p className="mt-1.5 font-body text-sm leading-relaxed text-muted-foreground">
                {feat.description}
              </p>
            </Card>
          ))}
        </div>
      </section>
    </main>
  );
}
