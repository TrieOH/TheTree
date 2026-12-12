import { Tabs } from "@base-ui/react/tabs";
import { useMediaQuery } from "@base-ui/react/unstable-use-media-query";
import {
  CircleHelp,
  Component,
  IdCard,
  KeySquare,
  Layers,
  Link2,
  Mail,
  User2,
} from "lucide-react";
import { useState } from "react";
import { cn } from "@/shared/lib/utils";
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
  "min-h-10 rounded-[7px] border border-input px-3 hover:bg-white/5 aria-pressed:border-accent/50 aria-pressed:bg-accent/12 aria-pressed:text-accent";
const separator = "mx-0.5 text-(--dim) panel-sm:mx-1";

function ApiKeys() {
  return (
    <ul className={list}>
      {[
        ["Billing", "billing-worker", "ix_7f3a"],
        ["Deployments", "deploy-bot", "ix_b281"],
      ].map(([name, service, prefix]) => (
        <li className={row} key={name}>
          <span className={serviceIcon}>
            <KeySquare size={17} aria-hidden />
          </span>
          <div>
            {name}
            <small className={hint}>{service}</small>
          </div>
          <code className={meta}>{prefix}••••</code>
        </li>
      ))}
    </ul>
  );
}

function Members() {
  return (
    <ul className={list}>
      {[
        ["JD", "Jamie Diaz", "Owner"],
        ["LM", "Leo Martins", "Admin"],
        ["AK", "Ana Kim", "Member"],
      ].map(([initials, name, role]) => (
        <li className={row} key={name}>
          <Avatar initials={initials} />
          {name}
          <span className={meta}>{role}</span>
        </li>
      ))}
    </ul>
  );
}

function Providers() {
  return (
    <ul className={list}>
      {(["GitHub", "Google"] as const).map((provider) => (
        <li className={row} key={provider}>
          <Logo name={provider} size={22} />
          {provider}
          <label className="ml-auto grid min-h-11 cursor-pointer items-center">
            <input
              className={cn(
                "w-9.5 cursor-pointer appearance-none rounded-full bg-[#646b78] p-0.75",
                "before:block before:size-4 before:rounded-full before:bg-white",
                "checked:bg-accent checked:before:translate-x-4 checked:before:bg-background",
                "motion-safe:before:transition-transform motion-safe:before:duration-160 motion-safe:before:ease-out",
              )}
              type="checkbox"
              defaultChecked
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
    <ul className={list}>
      {["full_name", "display_name", "picture_url"].map((field) => (
        <li className={row} key={field}>
          <code>{field}</code>
          <small className={hint}>string</small>
          <span className={meta}>
            {field === "full_name" ? "Required" : "Optional"}
          </span>
        </li>
      ))}
    </ul>
  );
}

function Emails() {
  const [reset, setReset] = useState(false);
  return (
    <>
      <div
        className="mb-3.5 flex gap-1.5"
        role="group"
        aria-label="Email template"
      >
        <button
          className={templateButton}
          type="button"
          aria-pressed={!reset}
          onClick={() => setReset(false)}
        >
          Verification
        </button>
        <button
          className={templateButton}
          type="button"
          aria-pressed={reset}
          onClick={() => setReset(true)}
        >
          Password reset
        </button>
      </div>
      <div
        className={cn(
          previewCard,
          "grid gap-3 p-3 text-muted-foreground panel-sm:p-5.5",
        )}
        aria-live="polite"
      >
        <small className={hint}>Orbit &lt;hello@orbit.example&gt;</small>
        <strong className="text-[1.25em] text-foreground">
          {reset ? "Reset your password" : "Verify your email"}
        </strong>
        {reset
          ? "Use this link to choose a new password for Orbit."
          : "Confirm your email address to sign in to Orbit."}
        <code className="text-accent">{"{{.ActionURL}}"}</code>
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
  const compact = useMediaQuery("(max-width: 820px)", {});
  return (
    <section className={section} id="product">
      <h2 className={sectionHeading}>One place for every identity.</h2>
      <p className="mt-4 leading-[1.6] text-muted-foreground home-sm:text-[17px]">
        Explore a sample project with people, services, and their sign-in
        methods.
      </p>
      <div
        className={cn(
          "ix-console mt-9 mb-2.5 overflow-clip rounded-xl border border-input bg-card text-xs/normal",
          "shadow-[0_0_0_7px_#ffffff08,0_20px_48px_#0004,0_0_100px_#d577100c]",
          "[--head:35px] [--row:53px] max-[390px]:-mx-1 panel-xs:text-[13px]",
          "panel-sm:mt-13 panel-sm:rounded-[14px] panel-sm:text-sm/normal panel-sm:[--head:42px] panel-sm:[--row:60px]",
        )}
      >
        <div
          className={cn(
            "flex h-13 items-center gap-0.75 border-b border-border px-2 font-[550]",
            "panel-xs:gap-1.5 panel-xs:px-3 panel-sm:h-15 panel-sm:gap-2.5 panel-sm:px-6 max-[681px]:text-xs/normal",
          )}
        >
          <Mark className="w-5.75 panel-sm:w-6" />
          <span className={separator}>/</span> Workspace{" "}
          <span className={separator}>/</span>
          <Layers size={16} aria-hidden /> Orbit
          <a
            className={cn(
              previewButton,
              "ml-auto flex w-10 items-center justify-center",
            )}
            href="#faq"
            aria-label="Frequently asked questions"
          >
            <CircleHelp size={18} />
          </a>
          <Avatar initials="JD" />
        </div>
        <Tabs.Root
          className="grid grid-cols-1 bg-background panel-md:grid-cols-[20%_minmax(0,1fr)]"
          defaultValue="Actors"
          orientation={compact ? "horizontal" : "vertical"}
        >
          <Tabs.List
            className={cn(
              "relative grid grid-cols-3 content-start gap-1 border-border bg-[#ffffff08] p-2",
              "max-[821px]:border-b panel-sm:grid-cols-6",
              "panel-md:grid-cols-1 panel-md:border-r panel-md:py-5 panel-lg:px-3.5",
            )}
            activateOnFocus
            aria-label="Project preview"
          >
            {sections.map(({ title, icon: Icon }) => (
              <Tabs.Tab
                className={cn(
                  "flex min-h-11 items-center gap-1 rounded-[7px] font-medium text-muted-foreground",
                  "hover:bg-white/5 hover:text-foreground aria-selected:text-accent",
                  "max-[821px]:justify-center panel-xs:gap-1.25 panel-xs:text-[13px]",
                  "panel-md:gap-2 panel-md:px-2.5 panel-md:text-sm/normal panel-lg:gap-3 panel-lg:px-3.5",
                )}
                key={title}
                value={title}
              >
                <Icon className="max-[390px]:w-3.5" size={17} aria-hidden />
                {title}
              </Tabs.Tab>
            ))}
            <Tabs.Indicator
              className={cn(
                "pointer-events-none absolute top-0 left-0 h-(--active-tab-height) w-(--active-tab-width)",
                "translate-x-(--active-tab-left) translate-y-(--active-tab-top)",
                "rounded-[7px] border border-accent/25 bg-accent/12",
                "motion-safe:transition-transform motion-safe:duration-230 motion-safe:ease-[cubic-bezier(0.2,0.8,0.2,1)]",
              )}
            />
          </Tabs.List>
          {/* Reserve four rows so filtering and switching tabs keep the frame steady. */}
          {sections.map(({ title, view: View, description }) => (
            <Tabs.Panel
              className={cn(
                "col-start-1 row-start-2 min-h-[calc(90px+var(--head)+4*var(--row))] min-w-0 px-2 pt-4 pb-4.5",
                "inert:invisible motion-safe:[&:not([hidden])]:animate-[ix-reveal_240ms_ease-out]",
                "panel-xs:px-3 panel-sm:min-h-[calc(124px+var(--head)+4*var(--row))] panel-sm:px-4.5 panel-sm:pt-7 panel-sm:pb-8",
                "panel-md:col-start-2 panel-md:row-start-1 panel-lg:px-7.5",
              )}
              key={title}
              value={title}
              keepMounted
            >
              {description && <Toolbar title={title}>{description}</Toolbar>}
              <View />
            </Tabs.Panel>
          ))}
        </Tabs.Root>
      </div>
    </section>
  );
}
