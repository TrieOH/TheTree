import { createFileRoute, useNavigate } from "@tanstack/react-router";
import { Component, Globe, IdCard, KeySquare, Link2, Mail } from "lucide-react";
import { ShadowButton } from "@/shared/ui/buttons/ShadowButton";
import { Dither } from "@/shared/ui/Dither";

export const Route = createFileRoute("/")({
  component: App,
});

const features = [
  {
    icon: Component,
    title: "Actors",
    description: "See who uses your app and end their sessions.",
  },
  {
    icon: Globe,
    title: "Verified domains",
    description:
      "Add a DNS record to prove a domain is yours. Tokens then include that domain.",
  },
  {
    icon: KeySquare,
    title: "API keys",
    description: "Create and revoke keys for your scripts and services.",
  },
  {
    icon: Link2,
    title: "OAuth",
    description:
      "Let users sign in with Google, GitHub or any OpenID Connect provider.",
  },
  {
    icon: IdCard,
    title: "Profiles",
    description: "Choose which fields to store for each user.",
  },
  {
    icon: Mail,
    title: "Emails",
    description:
      "Edit the verification and password reset emails your users get.",
  },
];

const steps = [
  {
    title: "Create a project",
    description:
      "Use one project per app. Users, keys and settings are kept separate.",
  },
  {
    title: "Install the SDK",
    description:
      "Install the SDK for your language and give it your project ID.",
  },
  {
    title: "Build your login",
    description: "Use our login form or build your own.",
  },
];

const snippet = `import { AuthProvider, ModernAuth } from
  "@trieoh/identityx-sdk-ts-react";

export function App() {
  return (
    <AuthProvider projectId="prj_…">
      <ModernAuth initialView="signin" />
    </AuthProvider>
  );
}`;

function App() {
  const { auth } = Route.useRouteContext();
  const navigate = useNavigate();
  const isAuthenticated = auth?.isAuthenticated;

  const goAuth = () => navigate({ to: "/auth" });
  const goAdmin = () => navigate({ to: "/admin" });

  return (
    <div className="min-h-screen">
      <main>
        <section className="relative isolate flex min-h-[72svh] flex-col items-center justify-center gap-16 px-6 pt-16 pb-10">
          <Dither
            className="pointer-events-none absolute inset-0 -z-10 opacity-60 [mask-composite:intersect] [mask-image:radial-gradient(ellipse_at_center,transparent_15%,black_75%),linear-gradient(to_bottom,black_55%,transparent)]"
            backgroundColor="transparent"
            waveColorVar="--foreground"
            pixelSize={3}
            colorNum={4}
            waveSpeed={0.04}
            mouseRadius={0.35}
            mouseEffect="ripple"
          />
          <h1 className="font-heading text-6xl font-bold tracking-tight sm:text-7xl">
            Identity
            <span className="text-[1.4em] leading-none text-accent">X</span>
          </h1>
          <div className="flex flex-wrap justify-center gap-3">
            {isAuthenticated ? (
              <ShadowButton
                variant="accent"
                value="Go to dashboard"
                className="px-4 py-2.5"
                onClick={goAdmin}
              />
            ) : (
              <>
                <ShadowButton
                  variant="accent"
                  value="Create account"
                  className="px-4 py-2.5"
                  onClick={goAuth}
                />
                <ShadowButton
                  variant="outline"
                  value="Sign in"
                  className="px-4 py-2.5"
                  onClick={goAuth}
                />
              </>
            )}
          </div>
        </section>

        <section className="mx-auto grid max-w-6xl items-center gap-12 px-6 pt-6 pb-16 md:pb-24 lg:grid-cols-[1fr_1.05fr]">
          <div>
            <h2 className="font-heading text-3xl font-bold leading-[1.1] tracking-tight md:text-4xl">
              Login and user accounts for your apps
            </h2>
            <p className="mt-6 max-w-[34rem] text-lg leading-relaxed text-muted-foreground">
              Add login, sign-up and password reset to your app with our SDK.
              The login page lives in your app.
            </p>
          </div>

          <figure className="overflow-hidden rounded-sm border border-primary bg-card shadow-[4px_4px_0_0_var(--color-accent)]">
            <figcaption className="border-b border-border px-4 py-2 text-xs text-muted-foreground">
              App.tsx
            </figcaption>
            <pre className="overflow-x-auto p-4 text-[13px] leading-relaxed">
              <code>{snippet}</code>
            </pre>
          </figure>
        </section>

        <section className="border-t border-border">
          <div className="mx-auto max-w-6xl px-6 py-16">
            <h2 className="font-heading text-2xl font-bold tracking-tight">
              Features
            </h2>
            <div className="mt-10 grid gap-px overflow-hidden rounded-sm border border-border bg-border sm:grid-cols-2 lg:grid-cols-3">
              {features.map((feat) => (
                <div key={feat.title} className="bg-background p-6">
                  <feat.icon className="size-5 text-accent" aria-hidden />
                  <h3 className="mt-4 font-heading font-semibold">
                    {feat.title}
                  </h3>
                  <p className="mt-1 text-sm leading-relaxed text-muted-foreground">
                    {feat.description}
                  </p>
                </div>
              ))}
            </div>
          </div>
        </section>

        <section className="border-t border-border bg-card">
          <div className="mx-auto max-w-6xl px-6 py-16">
            <h2 className="font-heading text-2xl font-bold tracking-tight">
              Getting started
            </h2>
            <ol className="mt-10 grid gap-8 md:grid-cols-3">
              {steps.map((step, i) => (
                <li key={step.title} className="flex gap-4">
                  <span className="flex size-8 shrink-0 items-center justify-center rounded-sm border border-primary font-heading text-sm font-bold shadow-[2px_2px_0_0_var(--color-accent)]">
                    {i + 1}
                  </span>
                  <div>
                    <h3 className="font-heading font-semibold">{step.title}</h3>
                    <p className="mt-1 text-sm leading-relaxed text-muted-foreground">
                      {step.description}
                    </p>
                  </div>
                </li>
              ))}
            </ol>
            <p className="mt-12 text-sm text-muted-foreground">
              SDKs available for{" "}
              <b className="font-medium text-foreground">Go</b>,{" "}
              <b className="font-medium text-foreground">TypeScript</b>,{" "}
              <b className="font-medium text-foreground">React</b> and{" "}
              <b className="font-medium text-foreground">Solid</b>.
            </p>
          </div>
        </section>
      </main>

      <footer className="border-t border-border">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-6 text-sm text-muted-foreground">
          <span>IdentityX by TrieOH</span>
          <ShadowButton
            variant="ghost"
            value={isAuthenticated ? "Dashboard" : "Sign in"}
            onClick={isAuthenticated ? goAdmin : goAuth}
          />
        </div>
      </footer>
    </div>
  );
}
