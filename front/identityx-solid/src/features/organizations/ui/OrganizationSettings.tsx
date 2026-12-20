import { Link, useNavigate } from "@tanstack/solid-router";
import { useQuery } from "@trieoh/front-core-solid";
import {
  deleteOrganization,
  getProfileByHandle,
  updateOrganization,
  upsertOrganizationProfile,
} from "@trieoh/identityx-api";
import type { Organization } from "@trieoh/identityx-api/schemas";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Button, cn, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import ExternalLink from "~icons/lucide/external-link";
import Github from "~icons/lucide/github";
import Instagram from "~icons/lucide/instagram";
import Linkedin from "~icons/lucide/linkedin";
import Trash2 from "~icons/lucide/trash-2";
import Twitter from "~icons/lucide/twitter";
import Youtube from "~icons/lucide/youtube";
import { profileFields } from "@/features/profiles/api/fields";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { httpMessage, httpStatus } from "@/features/admin/shell/errors";
import {
  checkHandle,
  Field,
  SettingsForm,
  value,
} from "@/features/admin/shell/Settings";
import { profileKeys } from "@/features/profiles/api";
import { ImageUploadAvatar } from "@/features/storage/ui/ImageUploadAvatar";
import { appQueryClient } from "@/shared/lib/query-client";
import { organizationKeys, organizationsQueryOptions } from "../api";

const SOCIAL_NETWORKS = [
  {
    key: "github",
    label: "GitHub",
    placeholder: "https://github.com/org",
    baseUrl: "https://github.com/",
    icon: Github,
  },
  {
    key: "x",
    label: "X",
    placeholder: "https://x.com/org",
    baseUrl: "https://x.com/",
    icon: Twitter,
  },
  {
    key: "linkedin",
    label: "LinkedIn",
    placeholder: "https://linkedin.com/company/org",
    baseUrl: "https://linkedin.com/company/",
    icon: Linkedin,
  },
  {
    key: "instagram",
    label: "Instagram",
    placeholder: "https://instagram.com/org",
    baseUrl: "https://instagram.com/",
    icon: Instagram,
  },
  {
    key: "youtube",
    label: "YouTube",
    placeholder: "https://youtube.com/@org",
    baseUrl: "https://youtube.com/@",
    icon: Youtube,
  },
] as const;

function formatSocialUrl(key: string, raw: string): string {
  const trimmed = raw.trim();
  if (!trimmed) return "";
  if (/^https?:\/\//i.test(trimmed)) return trimmed;
  if (trimmed.includes(".")) return `https://${trimmed}`;
  const network = SOCIAL_NETWORKS.find((n) => n.key === key);
  const handle = trimmed.replace(/^@+/, "");
  return network ? `${network.baseUrl}${handle}` : `https://${trimmed}`;
}
const fields = ["description", "website", "location", "contact_email"] as const;

export function OrganizationSettings(props: { org: Organization }) {
  const { auth } = useAuth();
  const navigate = useNavigate();
  const org = () => props.org;

  const [draftPhoto, setDraftPhoto] = createSignal<string>();
  const [uploadingPhoto, setUploadingPhoto] = createSignal(false);
  const [draftPublic, setDraftPublic] = createSignal<boolean>();
  const [draftSocials, setDraftSocials] =
    createSignal<Record<string, string>>();
  const [confirmDelete, setConfirmDelete] = createSignal(false);
  const [deleting, setDeleting] = createSignal(false);

  const photoUrl = () => draftPhoto() ?? org().pfp_url ?? "";
  const isPublic = () => draftPublic() ?? org().visibility === "public";
  const activeSocials = (): Record<string, string> =>
    draftSocials() ?? profile().data?.socials ?? {};

  const memberships = useQuery(() => organizationsQueryOptions());
  const role = () =>
    memberships().data?.find((item) => item.id === org().id)?.role;

  const profile = useQuery(() => ({
    queryKey: organizationKeys.profile(org().slug),
    queryFn: async () => {
      const res = await getProfileByHandle(org().slug, { organization: true });
      if (res.status !== 200) throw res;
      return profileFields(res.data.profile);
    },
  }));

  const refresh = () =>
    appQueryClient.invalidateQueries({ queryKey: organizationKeys.all });

  async function saveOrganization(data: FormData) {
    const slug = value(data, "slug");
    if (slug !== org().slug && !(await checkHandle(slug))) return;
    const res = await updateOrganization(org().id, {
      slug,
      name: value(data, "name"),
      pfp_url: photoUrl() || undefined,
      visibility: isPublic() ? "public" : "private",
    });
    if (res.status === 200) {
      const updated = res.data;
      appQueryClient.setQueryData<Organization>(
        organizationKeys.detail(updated.id),
        updated,
      );
      appQueryClient.setQueryData(
        organizationsQueryOptions().queryKey,
        (prev: (Organization & { role?: string })[] | undefined) =>
          prev?.map((item) =>
            item.id === updated.id ? { ...item, ...updated } : item,
          ),
      );
    }
    void appQueryClient.invalidateQueries({
      queryKey: profileKeys.publicProfiles(true),
    });
    setDraftPhoto(undefined);
    setDraftPublic(undefined);
    toast.success("Organization updated.");
  }

  async function saveProfile(data: FormData) {
    const collect = (keys: readonly string[]) =>
      Object.fromEntries(
        keys.filter((k) => value(data, k)).map((k) => [k, value(data, k)]),
      );
    const cleanedSocials = Object.fromEntries(
      Object.entries(activeSocials())
        .map(([k, v]) => [k, formatSocialUrl(k, v)] as const)
        .filter(([, v]) => Boolean(v)),
    );
    const nextProfile = { ...collect(fields), socials: cleanedSocials };
    await upsertOrganizationProfile(org().id, {
      profile: nextProfile,
      pfp_url: photoUrl() || org().pfp_url,
    });
    appQueryClient.setQueryData(
      ["organizations", "profile", org().slug],
      nextProfile,
    );
    void appQueryClient.invalidateQueries({
      queryKey: profileKeys.publicProfile(true, org().slug),
    });
    setDraftSocials(undefined);
    toast.success("Profile updated.");
  }

  async function runDelete() {
    if (deleting()) return;
    setDeleting(true);
    try {
      await deleteOrganization(org().id);
      await refresh();
      toast.success("Organization deleted.");
      setConfirmDelete(false);
      await navigate({ to: "/admin", replace: true });
    } catch (e) {
      if (httpStatus(e) === 409) {
        toast.error("Delete or transfer all active projects first.");
      } else {
        toast.error(httpMessage(e) ?? "Could not delete organization.");
      }
    } finally {
      setDeleting(false);
    }
  }

  return (
    <section class="space-y-5 py-2">
      <Show
        when={role() === "admin" || role() === "owner"}
        fallback={
          <p class="rounded-xl border border-border bg-card p-5 text-sm text-muted-foreground">
            Only organization administrators and owners can edit settings.
          </p>
        }
      >
        <SettingsForm
          title="Organization"
          description="Update the organization logo, name, handle, and visibility."
          disabled={uploadingPhoto()}
          onSave={saveOrganization}
        >
          <ImageUploadAvatar
            name={org().name}
            src={photoUrl()}
            label="Organization logo"
            onUploadingChange={setUploadingPhoto}
            onChange={setDraftPhoto}
          />
          <Field name="name" label="Name" required initial={org().name} />
          <Field
            name="slug"
            label="Handle"
            required
            initial={org().slug}
            max={39}
          />

          <div class="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border bg-background/40 px-3.5 py-3">
            <div class="space-y-0.5">
              <p class="text-xs font-medium text-foreground">
                Public organization
              </p>
              <p class="text-xs text-muted-foreground">
                Allow anyone to view this organization&apos;s public page and
                projects.
              </p>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={isPublic() ? "true" : "false"}
              aria-label="Public organization"
              onClick={() => setDraftPublic(!isPublic())}
              class={cn(
                "relative inline-flex h-5 w-9 shrink-0 items-center rounded-full border transition-colors",
                isPublic()
                  ? "border-accent/40 bg-accent"
                  : "border-border bg-muted",
              )}
            >
              <span
                class={cn(
                  "inline-block size-3.5 rounded-full bg-white shadow-xs transition-transform",
                  isPublic() ? "translate-x-4" : "translate-x-0.5",
                )}
              />
            </button>
          </div>

          <Show when={org().visibility === "public"}>
            <Link
              to="/org/$handle"
              params={{ handle: org().slug }}
              class="inline-flex items-center gap-1.5 text-xs font-medium text-accent hover:underline"
            >
              <ExternalLink class="size-3.5" aria-hidden="true" />
              View public page (/org/{org().slug})
            </Link>
          </Show>
        </SettingsForm>

        <Show
          when={profile().data}
          fallback={
            <p class="rounded-xl border border-border bg-card p-5 text-xs text-muted-foreground">
              {profile().isError
                ? "Could not load profile."
                : "Loading profile…"}
            </p>
          }
        >
          {(record) => (
            <SettingsForm
              title="Public profile"
              description="Details displayed on the organization's public page."
              onSave={saveProfile}
            >
              <Field
                name="description"
                label="Description"
                max={500}
                initial={record().description}
              />
              <div class="grid gap-3 sm:grid-cols-3">
                <Field
                  name="website"
                  label="Website"
                  type="url"
                  placeholder="https://..."
                  initial={record().website}
                />
                <Field
                  name="location"
                  label="Location"
                  max={100}
                  initial={record().location}
                />
                <Field
                  name="contact_email"
                  label="Contact email"
                  type="email"
                  initial={record().contact_email}
                />
              </div>

              <div class="space-y-2.5 pt-1">
                <span class="text-xs font-medium text-muted-foreground">
                  Social links
                </span>
                <div class="grid gap-3 sm:grid-cols-2">
                  <For each={SOCIAL_NETWORKS}>
                    {(network) => {
                      const Icon = network.icon;
                      return (
                        <div class="relative [&_label]:left-10">
                          <Icon
                            class="pointer-events-none absolute left-3.5 top-1/2 z-10 size-4 -translate-y-1/2 text-muted-foreground"
                            aria-hidden="true"
                          />
                          <InputLabel
                            {...accessInput}
                            inputClass={`${accessInput.inputClass} pl-10`}
                            name={`social_${network.key}`}
                            label={network.label}
                            placeholder={network.placeholder}
                            value={activeSocials()[network.key] ?? ""}
                            onInput={(e) =>
                              setDraftSocials({
                                ...activeSocials(),
                                [network.key]: e.currentTarget.value,
                              })
                            }
                            onBlur={(e) => {
                              const formatted = formatSocialUrl(
                                network.key,
                                e.currentTarget.value,
                              );
                              if (formatted !== e.currentTarget.value) {
                                setDraftSocials({
                                  ...activeSocials(),
                                  [network.key]: formatted,
                                });
                              }
                            }}
                          />
                        </div>
                      );
                    }}
                  </For>
                </div>
              </div>
            </SettingsForm>
          )}
        </Show>

        <Show when={org().owner_id === auth.profile()?.id}>
          <div class="overflow-hidden rounded-xl border border-destructive/30 bg-card text-sm">
            <div class="border-b border-destructive/20 px-4 py-3 sm:px-5">
              <h2 class="font-heading text-sm font-semibold tracking-tight text-destructive">
                Danger zone
              </h2>
              <p class="mt-0.5 text-xs text-muted-foreground">
                Permanently delete this organization. All active projects must
                be deleted or transferred first.
              </p>
            </div>
            <div class="flex items-center justify-end bg-background/30 px-4 py-3 sm:px-5">
              <Button
                type="button"
                size="sm"
                variant="destructive"
                disabled={deleting()}
                onClick={() => setConfirmDelete(true)}
              >
                <Trash2 class="size-3.5" aria-hidden="true" />
                Delete organization
              </Button>
            </div>
          </div>
        </Show>

        <Show when={confirmDelete()}>
          <Dialog
            open
            role="alertdialog"
            onOpenChange={(open) => {
              if (!open) setConfirmDelete(false);
            }}
            title={`Delete "${org().name}"?`}
            description="This permanently deletes the organization and cannot be undone."
            footer={
              <>
                <Button
                  type="button"
                  variant="ghost"
                  disabled={deleting()}
                  onClick={() => setConfirmDelete(false)}
                >
                  Cancel
                </Button>
                <Button
                  type="button"
                  variant="destructive"
                  disabled={deleting()}
                  onClick={() => void runDelete()}
                >
                  {deleting() ? "Deleting…" : "Delete organization"}
                </Button>
              </>
            }
          >
            <p class="text-sm text-muted-foreground">
              Make sure all active projects have been deleted or transferred
              first.
            </p>
          </Dialog>
        </Show>
      </Show>
    </section>
  );
}
