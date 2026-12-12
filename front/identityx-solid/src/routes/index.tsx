import { ThemeToggle } from "@/features/ThemeToggle";
import { createFileRoute, Link } from "@tanstack/solid-router";
import ArrowRight from "~icons/lucide/arrow-right";
import BookOpen from "~icons/lucide/book-open";
import Menu from "~icons/lucide/menu";
import Plus from "~icons/lucide/plus";
import X from "~icons/lucide/x";
import type { JSX } from "@solidjs/web";
import { createSignal, Show } from "solid-js";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Brand, HeroMark, Logo } from "@/features/home/Brand";
import { Features } from "@/features/home/Features";
import { Quickstart } from "@/features/home/Quickstart";
import {
  action,
  iconButton,
  pageRow,
  section,
  sectionHeading,
} from "@/features/home/styles";
import { cn } from "@trieoh/ui-solid";

export const Route = createFileRoute("/")({
  component: Home,
});

const questions = [
  {
    question: "How do I run the Solid example?",
    answer:
      "Create a project in your dashboard and copy its ID. Run the install command in your Solid app, then replace prj_demo in App.tsx with your project ID.",
  },
  {
    question: "Where does the login page live?",
    answer:
      "In your app. Drop in a ready-made form or use the SDK to connect your own interface to IdentityX.",
  },
  {
    question: "Can I use IdentityX for multiple apps?",
    answer:
      "Yes. Create one project per app to keep users, API keys, verified domains, and sign-in settings separate.",
  },
  {
    question: "Can people sign in with Google or GitHub?",
    answer:
      "Yes. Add Google, GitHub, or another OpenID Connect provider to your project. The login form shows the providers you enable.",
  },
  {
    question: "What can I customize?",
    answer:
      "Choose which fields to store in user profiles and edit the verification and password reset emails your users receive.",
  },
];

function Home() {
  const { isAuthenticated: signedIn } = useAuth();
  // `/auth` lives in this app, so go there without a page reload. `/admin` is
  // served by another app behind the same origin, so it needs a real navigation.
  function DestLink(props: { class?: string; children: JSX.Element }) {
    return (
      <Show
        when={signedIn()}
        fallback={
          <Link to="/auth" class={props.class}>
            {props.children}
          </Link>
        }
      >
        <a href="/admin" class={props.class}>
          {props.children}
        </a>
      </Show>
    );
  }
  const [open, setOpen] = createSignal(false, { name: "navigationOpen" });
  let menuButton!: HTMLButtonElement;

  return (
    <div
      class="ix bg-background font-body text-base text-foreground tracking-[-0.018em] wrap-normal"
      id="top"
    >
      <header
        class={cn(
          pageRow,
          "relative z-1 h-17 border-b border-border text-[15px] font-medium home-md:h-[clamp(64px,8.6svh,82px)]",
        )}
        onKeyDown={(event) => {
          if (open() && event.key === "Escape") {
            setOpen(false);
            menuButton.focus();
          }
        }}
        onFocusOut={(event) => {
          const target = event.relatedTarget;
          if (!(target instanceof Node && event.currentTarget.contains(target)))
            setOpen(false);
        }}
      >
        <Brand />
        <div class="flex items-center gap-1 home-xs:gap-3 home-lg:gap-5">
          <ThemeToggle label="Toggle color theme" />
          {!signedIn() && (
            <DestLink class="py-3 hover:text-accent">
              Sign in
            </DestLink>
          )}
          <DestLink
            class={cn(
              action({ size: "small" }),
              !signedIn() && "hidden min-[921px]:inline-flex",
            )}
          >
            {signedIn() ? "Dashboard" : "Get started"}{" "}
            <ArrowRight width={16} height={16} aria-hidden="true" />
          </DestLink>
          <button
            type="button"
            class={cn(iconButton, "-mr-2.5 home-md:hidden")}
            ref={(el) => {
              menuButton = el;
            }}
            aria-label="Navigation"
            aria-expanded={open() ? "true" : "false"}
            aria-controls="sections"
            onClick={() => setOpen(!open())}
          >
            {open() ? (
              <X width={24} height={24} />
            ) : (
              <Menu width={24} height={24} />
            )}
          </button>
        </div>
        <nav
          class={cn(
            "absolute left-1/2 hidden -translate-x-1/2 text-muted-foreground",
            "max-[861px]:top-full max-[861px]:w-full max-[861px]:rounded-[10px]",
            "max-[861px]:border max-[861px]:border-input max-[861px]:bg-card max-[861px]:p-2 max-[861px]:shadow-[0_10px_30px_#0006]",
            "home-md:flex home-md:items-center home-md:gap-3 home-lg:gap-[clamp(24px,2.6vw,40px)]",
            open() && "max-[861px]:grid",
          )}
          id="sections"
          aria-label="On this page"
        >
          {["Product", "Quickstart", "SDKs", "FAQ"].map((section) => (
            <a
              class="py-3 hover:text-accent max-[861px]:px-3"
              href={`#${section.toLowerCase()}`}
              onClick={() => setOpen(false)}
            >
              {section}
            </a>
          ))}
        </nav>
      </header>
      <main
        id="main-content"
        class="isolate overflow-clip bg-[radial-gradient(ellipse_55%_280px_at_50%_0,#df801013,transparent)]"
      >
        <div
          class={cn(
            "relative grid min-h-[clamp(280px,38.5svh,390px)] content-center justify-items-center",
            "bg-[linear-gradient(var(--color-background),transparent_60px)] px-4.5 pt-[clamp(17px,3.5svh,36px)] pb-[clamp(24px,4svh,40px)] text-center",
            "home-sm:pt-7 home-sm:pb-8.5 home-md:pt-5 home-md:pb-7",
          )}
        >
          <HeroMark />
          <h1
            class={cn(
              "font-heading text-[clamp(44px,min(13vw,6.8svh),62px)] leading-[1.02] font-[550] tracking-[-0.071em]",
              "home-sm:text-[clamp(42px,8.4vw,62px)] home-md:text-[clamp(54px,min(6.4vw,8.75svh),88px)]",
            )}
          >
            From code{" "}
            <span class="text-accent max-[621px]:block">to sign-in.</span>
          </h1>
          <p
            class={cn(
              "mt-[clamp(10px,1.6svh,18px)] text-[clamp(16px,2.05svh,19px)] text-muted-foreground",
              "max-[621px]:mt-3.75 max-[621px]:max-w-93.75 max-[621px]:text-balance max-[381px]:text-[15px]",
            )}
          >
            Start with the Solid SDK or build your own UI.{" "}
            <br class="max-[621px]:hidden" />
            IdentityX handles accounts, sessions, and password resets.
          </p>
          <div class="mt-5.25 flex items-center gap-2 home-xs:gap-2.5 home-sm:mt-[clamp(16px,2.55svh,28px)] home-sm:gap-3.5">
            <DestLink class={action({ variant: "primary" })}>
              {signedIn() ? "Dashboard" : "Create project"}{" "}
              <ArrowRight width={18} height={18} aria-hidden="true" />
            </DestLink>
            <a class={action({ variant: "outline" })} href="#quickstart">
              <BookOpen width={18} height={18} aria-hidden="true" /> Quickstart
            </a>
          </div>
        </div>
        <Quickstart />
        <div
          id="sdks"
          class={cn(
            pageRow,
            "mt-[clamp(50px,7svh,82px)] grid scroll-mt-6 grid-cols-2 gap-x-4 gap-y-5 border-y border-border py-6.25",
            "home-sm:flex home-sm:gap-5 home-sm:py-7.5 home-md:gap-0 home-md:py-10.5 home-md:pr-[3%]",
          )}
        >
          <span class="col-span-2 text-muted-foreground">Available SDKs</span>
          {(["React", "TypeScript", "Solid", "Go"] as const).map((name) => (
            <b class="flex items-center gap-2 font-heading text-lg leading-[normal] font-semibold tracking-[-0.046em] home-md:gap-3 home-md:text-[23px]">
              <Logo
                name={name}
                size={name === "Go" ? 48 : 29}
                class={
                  name === "Go"
                    ? "max-[861px]:h-5.75 max-[861px]:w-8.5"
                    : "max-[861px]:size-5.75"
                }
              />
              {name}
            </b>
          ))}
        </div>
        <Features />
        <section
          class={cn(
            section,
            "grid gap-6.5 border-t border-border home-md:grid-cols-[0.8fr_1.2fr] home-md:gap-0",
          )}
          id="faq"
        >
          <h2 class={sectionHeading}>FAQ</h2>
          <div>
            {questions.map(({ question, answer }) => (
              <details class="group border-b border-border">
                <summary class="flex list-none items-center justify-between gap-3 py-5 font-[520] home-sm:text-[18px] [&::-webkit-details-marker]:hidden">
                  {question}
                  <Plus
                    class="shrink-0 text-accent group-open:rotate-45 motion-safe:transition-transform motion-safe:duration-180"
                    width={20}
                    height={20}
                    aria-hidden="true"
                  />
                </summary>
                <p class="mb-5 leading-[1.6] text-muted-foreground">{answer}</p>
              </details>
            ))}
          </div>
        </section>
      </main>
      <footer class={cn(pageRow, "border-t border-border py-9")}>
        <Brand />
        <DestLink class={action({ variant: "primary" })}>
          {signedIn() ? "Dashboard" : "Get started"}{" "}
          <ArrowRight width={18} height={18} aria-hidden="true" />
        </DestLink>
      </footer>
    </div>
  );
}
