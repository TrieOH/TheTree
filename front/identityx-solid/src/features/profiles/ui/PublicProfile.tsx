import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { Link } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { accessibleProjectsQuery } from "../api/public";
import { publicProfileQuery, publicProjectsQuery } from "../api/public";
import {
  Avatar,
  Button,
  buttonVariants,
  cn,
  Link as TextLink,
  Skeleton,
  StatusPage,
  toast,
} from "@trieoh/ui-solid";
import { For, Show, createMemo, type Component } from "solid-js";
import { dynamic } from "@solidjs/web";
import Globe from "~icons/lucide/globe";
import Github from "~icons/lucide/github";
import Instagram from "~icons/lucide/instagram";
import Linkedin from "~icons/lucide/linkedin";
import Twitter from "~icons/lucide/twitter";
import Youtube from "~icons/lucide/youtube";
import MapPin from "~icons/lucide/map-pin";
import Mail from "~icons/lucide/mail";
import LinkIcon from "~icons/lucide/link";
import ArrowLeft from "~icons/lucide/arrow-left";
import ArrowUpRight from "~icons/lucide/arrow-up-right";
import Building from "~icons/lucide/building-2";
import RefreshCw from "~icons/lucide/refresh-cw";
import UserX from "~icons/lucide/user-x";
import { TopBar } from "@/features/admin/shell/TopBar";
import { artwork } from "../model/artwork";

import { httpStatus } from "@/features/admin/shell/errors";
import { LoadError, describeFailure } from "@/features/admin/shell/LoadError";

const socialLinks: Partial<Record<string, { label: string; icon: Component }>> =
  {
    github: { label: "GitHub", icon: Github },
    x: { label: "X", icon: Twitter },
    instagram: { label: "Instagram", icon: Instagram },
    linkedin: { label: "LinkedIn", icon: Linkedin },
    youtube: { label: "YouTube", icon: Youtube },
  };

async function share() {
  try {
    await navigator.clipboard.writeText(location.origin + location.pathname);
    toast.success("Profile link copied.");
  } catch {
    toast.error("Could not copy link.");
  }
}
/** Takes the place of a profile that is private, does not exist or failed to load. */
function Unavailable(props: {
  organization: boolean;
  /** Set when the profile failed to load. */
  error?: unknown;
  onRetry: () => void;
}) {
  const failure = () =>
    props.error ? describeFailure(props.error, "this profile") : undefined;
  const Icon = dynamic(
    () => failure()?.icon ?? (props.organization ? Building : UserX),
  );
  return (
    <StatusPage
      icon={
        <Icon />
      }
      title={
        failure()?.title ??
        (props.organization ? "Organization not found" : "Profile not found")
      }
      description={
        failure()?.reason ?? "This profile is private or does not exist."
      }
      actions={
        <Show
          when={failure() && !failure()?.final}
          fallback={
            <Link to="/" class={buttonVariants()}>
              <ArrowLeft class="size-3.5" aria-hidden="true" />
              Go to home
            </Link>
          }
        >
          <Button onClick={() => props.onRetry()}>
            <RefreshCw class="size-3.5" aria-hidden="true" />
            Try again
          </Button>
        </Show>
      }
    />
  );
}

export function PublicProfile(props: {
  organization: boolean;
  handle: string;
}) {
  const query = useQuery(() =>
    publicProfileQuery(props.handle, props.organization),
  );
  const projects = useQuery(() =>
    publicProjectsQuery(props.handle, props.organization),
  );
  // The console is for people who already have access: the link only shows for projects the
  // signed-in viewer can open, so visitors and non-members get a plain card.
  const { isAuthenticated } = useAuth();
  const accessible = useQuery(() => ({
    ...accessibleProjectsQuery(),
    enabled: props.organization && isAuthenticated(),
  }));
  const canOpen = (id: string) => accessible().data?.has(id) ?? false;
  const pattern = createMemo(() => artwork(props.handle));
  const missing = () =>
    query().data === null || httpStatus(query().error) === 404;
  const projectMessage = () =>
    projects().isPending ? "Loading projects…" : "No public projects yet.";
  return (
    <div class="ix min-h-svh bg-background font-body text-foreground">
      <TopBar title={"@" + props.handle} />
      <main class="mx-auto max-w-4xl space-y-8 px-4 py-6 sm:px-8 sm:py-12">
        <Show
          when={!query().isError && query().data}
          fallback={
            <Show
              when={!query().isPending}
              fallback={
                <div role="status">
                  <span class="sr-only">Loading profile…</span>
                  <Skeleton class="h-80 w-full rounded-2xl" />
                </div>
              }
            >
              <Unavailable
                organization={props.organization}
                error={missing() ? undefined : query().error}
                onRetry={() => void query().refetch()}
              />
            </Show>
          }
        >
          {(record) => {
            return (
              <>
                <article class="overflow-hidden rounded-2xl border border-border bg-card">
                  <div
                    aria-hidden="true"
                    class="relative h-28 overflow-hidden sm:h-40"
                    style={{
                      background:
                        "linear-gradient(110deg, #1b202b, hsl(" +
                        pattern().hue +
                        " 46% 32%))",
                    }}
                  >
                    <svg
                      class="absolute inset-0 size-full"
                      viewBox="0 0 320 112"
                      preserveAspectRatio="none"
                    >
                      <path
                        d={pattern().d}
                        fill="none"
                        stroke="#ffffff55"
                        stroke-width=".42"
                      />
                    </svg>
                  </div>
                  <div class="px-5 pb-7 sm:px-8">
                    <div class="relative -mt-10 flex items-end justify-between gap-2 sm:-mt-12">
                      <Avatar
                        name={record().name}
                        src={resolveStorageUrl(record().pfp_url) || undefined}
                        shape={props.organization ? "soft" : "pill"}
                        class={
                          "size-21 overflow-hidden border-4 border-card bg-background text-2xl font-semibold text-accent sm:size-25 " +
                          (props.organization ? "rounded-2xl" : "rounded-full")
                        }
                      />
                      <Button
                        variant="outline"
                        size="icon"
                        aria-label="Copy profile link"
                        title="Copy profile link"
                        onClick={share}
                      >
                        <LinkIcon class="size-4" aria-hidden="true" />
                      </Button>
                    </div>
                    <div class="mt-5 flex flex-wrap items-center gap-x-3 gap-y-1">
                      <h1 class="font-heading text-3xl font-semibold tracking-tight wrap-anywhere">
                        {record().name}
                      </h1>
                      <Show when={props.organization}>
                        <span class="rounded-md bg-foreground/5 px-2 py-1 text-xs text-muted-foreground">
                          Organization
                        </span>
                      </Show>
                    </div>
                    <p class="mt-1 text-sm text-muted-foreground wrap-anywhere">
                      @{props.handle}
                    </p>
                    <Show when={record().description}>
                      <p class="mt-5 max-w-2xl whitespace-pre-wrap leading-relaxed wrap-anywhere">
                        {record().description}
                      </p>
                    </Show>
                    <div class="mt-5 flex flex-wrap gap-x-5 gap-y-3 text-sm text-muted-foreground empty:hidden *:flex *:min-w-0 *:items-center *:gap-2 [&_svg]:size-4 [&_svg]:shrink-0 [&_a:hover]:text-accent wrap-anywhere">
                      <Show when={record().location}>
                        <span>
                          <MapPin />
                          {record().location}
                        </span>
                      </Show>
                      <Show when={record().website}>
                        {(href) => (
                          <TextLink
                            href={href().href}
                            external
                            class="text-inherit"
                          >
                            <Globe />
                            {href().host}
                          </TextLink>
                        )}
                      </Show>
                      <Show when={record().contact_email}>
                        <TextLink
                          href={"mailto:" + record().contact_email}
                          class="text-inherit"
                        >
                          <Mail />
                          {record().contact_email}
                        </TextLink>
                      </Show>
                    </div>
                    <Show when={record().links.length}>
                      <div class="mt-6 flex flex-wrap gap-2 border-t border-border pt-5">
                        <For each={record().links}>
                          {({ network, href }) => {
                            const social = socialLinks[network];
                            const label = social?.label ?? network;
                            const Icon = social?.icon ?? ArrowUpRight;
                            return (
                              <TextLink
                                class={cn(
                                  buttonVariants({
                                    variant: "outline",
                                    size: "icon",
                                  }),
                                  "text-foreground [&_svg]:size-4",
                                )}
                                href={href}
                                external
                                aria-label={label}
                                title={label}
                              >
                                <span aria-hidden="true">
                                  <Icon />
                                </span>
                              </TextLink>
                            );
                          }}
                        </For>
                      </div>
                    </Show>
                  </div>
                </article>
                <Show when={props.organization}>
                  <section>
                    <h2 class="mb-4 flex items-center gap-2 font-heading text-lg font-semibold">
                      Projects{" "}
                      <span class="rounded-md bg-foreground/5 px-2 py-1 text-xs text-muted-foreground">
                        {projects().data?.length ?? "…"}
                      </span>
                    </h2>
                    <div class="grid gap-3 sm:grid-cols-2">
                      <For
                        each={projects().data}
                        fallback={
                          <Show
                            when={projects().isError}
                            fallback={
                              <p class="col-span-full rounded-xl border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
                                {projectMessage()}
                              </p>
                            }
                          >
                            <LoadError
                              class="col-span-full"
                              what="projects"
                              error={projects().error}
                              onRetry={() => void projects().refetch()}
                            />
                          </Show>
                        }
                      >
                        {(project) => {
                          const body = (
                            <>
                              <Avatar
                                name={project.name}
                                src={resolveStorageUrl(project.logo_url) || undefined}
                                class="size-11 shrink-0 rounded-xl bg-accent/10 text-accent"
                              />
                              <div class="min-w-0 flex-1">
                                <h3 class="truncate font-medium">
                                  {project.name}
                                </h3>
                                <p class="truncate text-sm text-muted-foreground">
                                  @{project.brand_slug}
                                </p>
                              </div>
                            </>
                          );
                          return (
                            <Show
                              when={canOpen(project.id)}
                              fallback={
                                <article class="flex min-w-0 items-center gap-3 rounded-xl border border-border bg-card p-5">
                                  {body}
                                </article>
                              }
                            >
                              <Link
                                to="/admin/projects/$projectID"
                                params={{ projectID: project.id }}
                                class="group flex min-w-0 items-center gap-3 rounded-xl border border-border bg-card p-5 hover:border-accent/60 focus-visible:outline-2 focus-visible:outline-ring"
                              >
                                {body}
                                <ArrowUpRight class="size-4 shrink-0 text-muted-foreground group-hover:text-accent" />
                              </Link>
                            </Show>
                          );
                        }}
                      </For>
                    </div>
                  </section>
                </Show>
              </>
            );
          }}
        </Show>
      </main>
    </div>
  );
}
