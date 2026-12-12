import CircleHelp from "~icons/lucide/circle-question-mark";
import Component from "~icons/lucide/component";
import IdCard from "~icons/lucide/id-card";
import KeySquare from "~icons/lucide/key-square";
import Layers from "~icons/lucide/layers";
import Link2 from "~icons/lucide/link-2";
import Mail from "~icons/lucide/mail";
import User2 from "~icons/lucide/user-round";
import { createSignal, onCleanup } from "solid-js";
import { cn } from "@trieoh/ui-solid";
import { ActorTable } from "./ActorTable";
import { Logo, Mark } from "./Brand";
import {
  Avatar,
  previewButton,
  previewCard,
  serviceIcon,
  Toolbar,
} from "./PreviewUI";
import { section, sectionHeading } from "./styles";

const list = cn(previewCard, "[&>li+li]:border-t [&>li+li]:border-border");
const row =
  "flex min-h-[calc(var(--row)+10px)] items-center gap-2.5 p-3 font-medium panel-sm:px-4.5";
const meta = "ml-auto text-muted-foreground";
const hint = "block text-[0.92em] font-normal text-(--dim)";
const templateButton =
  "min-h-10 rounded-[7px] border border-input px-3 hover:bg-foreground/5 aria-pressed:border-accent/50 aria-pressed:bg-accent/12 aria-pressed:text-accent";
const separator = "mx-0.5 text-(--dim) panel-sm:mx-1";

function ApiKeys() {
  return (
    <ul class={list}>
      {[
        ["Billing", "billing-worker", "ix_7f3a"],
        ["Deployments", "deploy-bot", "ix_b281"],
      ].map(([name, service, prefix]) => (
        <li class={row}>
          <span class={serviceIcon}>
            <KeySquare width={17} height={17} aria-hidden="true" />
          </span>
          <div>
            {name}
            <small class={hint}>{service}</small>
          </div>
          <code class={meta}>{prefix}••••</code>
        </li>
      ))}
    </ul>
  );
}

function Members() {
  return (
    <ul class={list}>
      {[
        ["JD", "Jamie Diaz", "Owner"],
        ["LM", "Leo Martins", "Admin"],
        ["AK", "Ana Kim", "Member"],
      ].map(([initials, name, role]) => (
        <li class={row}>
          <Avatar initials={initials} />
          {name}
          <span class={meta}>{role}</span>
        </li>
      ))}
    </ul>
  );
}

function Providers() {
  return (
    <ul class={list}>
      {(["GitHub", "Google"] as const).map((provider) => (
        <li class={row}>
          <Logo name={provider} size={22} />
          {provider}
          <label class="ml-auto grid min-h-11 cursor-pointer items-center">
            <input
              class={cn(
                "w-9.5 cursor-pointer appearance-none rounded-full bg-[#646b78] p-0.75",
                "before:block before:size-4 before:rounded-full before:bg-white",
                "checked:bg-accent checked:before:translate-x-4 checked:before:bg-background",
                "motion-safe:before:transition-transform motion-safe:before:duration-160 motion-safe:before:ease-out",
              )}
              type="checkbox"
              checked
              aria-label={`Sign in with ${provider}`}
            />
          </label>
        </li>
      ))}
    </ul>
  );
}

function ProfileFields() {
  return (
    <ul class={list}>
      {["full_name", "display_name", "picture_url"].map((field) => (
        <li class={row}>
          <code>{field}</code>
          <small class={hint}>string</small>
          <span class={meta}>
            {field === "full_name" ? "Required" : "Optional"}
          </span>
        </li>
      ))}
    </ul>
  );
}

function Emails() {
  const [reset, setReset] = createSignal(false, { name: "resetTemplate" });
  return (
    <>
      <div class="mb-3.5 flex gap-1.5" role="group" aria-label="Email template">
        <button
          class={templateButton}
          type="button"
          aria-pressed={!reset() ? "true" : "false"}
          onClick={() => setReset(false)}
        >
          Verification
        </button>
        <button
          class={templateButton}
          type="button"
          aria-pressed={reset() ? "true" : "false"}
          onClick={() => setReset(true)}
        >
          Password reset
        </button>
      </div>
      <div
        class={cn(
          previewCard,
          "grid gap-3 p-3 text-muted-foreground panel-sm:p-5.5",
        )}
        aria-live="polite"
      >
        <small class={hint}>Orbit &lt;hello@orbit.example&gt;</small>
        <strong class="text-[1.25em] text-foreground">
          {reset() ? "Reset your password" : "Verify your email"}
        </strong>
        {reset()
          ? "Use this link to choose a new password for Orbit."
          : "Confirm your email address to sign in to Orbit."}
        <code class="text-accent">{"{{.ActionURL}}"}</code>
      </div>
    </>
  );
}

const sections = [
  {
    title: "API keys",
    icon: KeySquare,
    view: ApiKeys,
    description: "Service credentials",
  },
  { title: "Actors", icon: Component, view: ActorTable, description: "" },
  {
    title: "Members",
    icon: User2,
    view: Members,
    description: "Project access",
  },
  {
    title: "OAuth",
    icon: Link2,
    view: Providers,
    description: "Sign-in providers",
  },
  {
    title: "Profiles",
    icon: IdCard,
    view: ProfileFields,
    description: "Profile schema",
  },
  {
    title: "Emails",
    icon: Mail,
    view: Emails,
    description: "Message templates",
  },
] as const;

export function Features() {
  const narrow = matchMedia("(max-width: 820px)");
  const [compact, setCompact] = createSignal(narrow.matches, {
    name: "compactTabs",
  });
  const update = () => setCompact(narrow.matches);
  narrow.addEventListener("change", update);
  onCleanup(() => narrow.removeEventListener("change", update));

  const [selected, select] = createSignal(1, { name: "projectTab" });
  const tabs: HTMLButtonElement[] = [];
  function navigateTabs(event: KeyboardEvent) {
    const forward = compact() ? "ArrowRight" : "ArrowDown";
    const back = compact() ? "ArrowLeft" : "ArrowUp";
    const last = sections.length - 1;
    const index = selected();
    let next: number;
    switch (event.key) {
      case "Home":
        next = 0;
        break;
      case "End":
        next = last;
        break;
      case forward:
        next = index === last ? 0 : index + 1;
        break;
      case back:
        next = index === 0 ? last : index - 1;
        break;
      default:
        return;
    }
    event.preventDefault();
    select(next);
    tabs[next].focus();
  }
  return (
    <section class={section} id="product">
      <h2 class={sectionHeading}>One place for every identity.</h2>
      <p class="mt-4 leading-[1.6] text-muted-foreground home-sm:text-[17px]">
        Explore a sample project with people, services, and their sign-in
        methods.
      </p>
      <div
        class={cn(
          "ix-console mt-9 mb-2.5 overflow-clip rounded-xl border border-input bg-card text-xs/normal",
          "shadow-[0_0_0_7px_#ffffff08,0_20px_48px_#0004,0_0_100px_#d577100c]",
          "[--head:35px] [--row:53px] max-[390px]:-mx-1 panel-xs:text-[13px]",
          "panel-sm:mt-13 panel-sm:rounded-[14px] panel-sm:text-sm/normal panel-sm:[--head:42px] panel-sm:[--row:60px]",
        )}
      >
        <div
          class={cn(
            "flex h-13 items-center gap-0.75 border-b border-border px-2 font-[550]",
            "panel-xs:gap-1.5 panel-xs:px-3 panel-sm:h-15 panel-sm:gap-2.5 panel-sm:px-6 max-[681px]:text-xs/normal",
          )}
        >
          <Mark class="w-5.75 panel-sm:w-6" />
          <span class={separator}>/</span> Workspace{" "}
          <span class={separator}>/</span>
          <Layers width={16} height={16} aria-hidden="true" /> Orbit
          <a
            class={cn(
              previewButton,
              "ml-auto flex w-10 items-center justify-center",
            )}
            href="#faq"
            aria-label="Frequently asked questions"
          >
            <CircleHelp width={18} height={18} />
          </a>
          <Avatar initials="JD" />
        </div>
        <div class="grid grid-cols-1 bg-background panel-md:grid-cols-[20%_minmax(0,1fr)]">
          <div
            class={cn(
              "relative grid grid-cols-3 content-start gap-1 border-border bg-foreground/3 p-2",
              "max-[821px]:border-b panel-sm:grid-cols-6",
              "panel-md:grid-cols-1 panel-md:border-r panel-md:py-5 panel-lg:px-3.5",
            )}
            role="tablist"
            aria-orientation={compact() ? "horizontal" : "vertical"}
            onKeyDown={navigateTabs}
            aria-label="Project preview"
          >
            {sections.map(({ title, icon: Icon }, index) => (
              <button
                class={cn(
                  "flex min-h-11 items-center gap-1 rounded-[7px] font-medium text-muted-foreground",
                  "hover:bg-foreground/5 hover:text-foreground aria-selected:text-accent",
                  "max-[821px]:justify-center panel-xs:gap-1.25 panel-xs:text-[13px]",
                  "panel-md:gap-2 panel-md:px-2.5 panel-md:text-sm/normal panel-lg:gap-3 panel-lg:px-3.5",
                )}
                type="button"
                role="tab"
                id={`tab-${index}`}
                ref={(node) => {
                  tabs[index] = node;
                }}
                aria-selected={selected() === index ? "true" : "false"}
                aria-controls={`panel-${index}`}
                tabindex={selected() === index ? 0 : -1}
                onClick={() => select(index)}
              >
                <Icon
                  class="max-[390px]:w-3.5"
                  width={17}
                  height={17}
                  aria-hidden="true"
                />
                {title}
              </button>
            ))}
            {/* The indicator starts in the first grid cell. Travel by one cell plus the grid gap. */}
            <div
              aria-hidden="true"
              style={{
                "--tab": selected(),
                "--col": selected() % 3,
                "--row": Math.floor(selected() / 3),
              }}
              class={cn(
                "pointer-events-none absolute inset-0 col-start-1 col-end-2 row-start-1 row-end-2 rounded-[7px] border border-accent/25 bg-accent/12",
                "translate-x-[calc((100%+0.25rem)*var(--col))] translate-y-[calc((100%+0.25rem)*var(--row))]",
                "panel-sm:translate-x-[calc((100%+0.25rem)*var(--tab))] panel-sm:translate-y-0",
                "panel-md:translate-x-0 panel-md:translate-y-[calc((100%+0.25rem)*var(--tab))]",
                "motion-safe:transition-transform motion-safe:duration-230 motion-safe:ease-out",
              )}
            />
          </div>
          {/* Reserve four rows so filtering and switching tabs keep the frame steady. */}
          {sections.map(({ title, view: View, description }, index) => (
            <div
              class={cn(
                "col-start-1 row-start-2 min-h-[calc(90px+var(--head)+4*var(--row))] min-w-0 px-2 pt-4 pb-4.5",
                "inert:invisible motion-safe:[&:not([inert])]:animate-[ix-reveal_240ms_ease-out]",
                "panel-xs:px-3 panel-sm:min-h-[calc(124px+var(--head)+4*var(--row))] panel-sm:px-4.5 panel-sm:pt-7 panel-sm:pb-8",
                "panel-md:col-start-2 panel-md:row-start-1 panel-lg:px-7.5",
              )}
              role="tabpanel"
              id={`panel-${index}`}
              aria-labelledby={`tab-${index}`}
              tabindex={0}
              inert={selected() !== index}
            >
              {description && <Toolbar title={title}>{description}</Toolbar>}
              <View />
            </div>
          ))}
        </div>
      </div>
    </section>
  );
}
