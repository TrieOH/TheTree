import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import type {
  ProjectMember,
  OrganizationMember,
} from "@trieoh/identityx-api/schemas";
import { Avatar, Badge, CopyButton, toast } from "@trieoh/ui-solid";
import { Show } from "solid-js";

export function MemberIdentity(props: {
  member: ProjectMember | OrganizationMember;
  displayName?: string;
  isMe: boolean;
}) {
  const shortId = () =>
    props.member.actor_id.length > 14
      ? props.member.actor_id.slice(0, 8) +
        "…" +
        props.member.actor_id.slice(-4)
      : props.member.actor_id;

  return (
    <div class="flex min-w-0 items-center gap-3">
      <Avatar
        size="md"
        shape="pill"
        name={
          props.member.handle || props.member.email || props.member.actor_id
        }
        src={resolveStorageUrl(props.member.pfp_url) || undefined}
        class="size-9 border-accent/20 bg-accent/10 text-accent"
      />
      <div class="min-w-0 flex-1">
        <Show
          when={props.displayName}
          fallback={
            <div class="flex items-center gap-1.5">
              <span
                class="max-w-[30vw] truncate font-mono text-xs text-foreground"
                title={props.member.actor_id}
              >
                {props.member.actor_id}
              </span>
              <Show when={props.isMe}>
                <Badge variant="outline" shape="soft">
                  you
                </Badge>
              </Show>
              <CopyButton
                size="sm"
                text={props.member.actor_id}
                label="Copy actor ID"
                copiedLabel="Copied"
                onCopied={() => toast.success("Actor ID copied")}
              />
            </div>
          }
        >
          {(label) => (
            <>
              <div class="ix-member-label flex items-center gap-2">
                <span
                  title={label()}
                  class="truncate font-medium text-foreground"
                >
                  {label()}
                </span>
                <Show when={props.isMe}>
                  <Badge variant="outline" shape="soft">
                    you
                  </Badge>
                </Show>
              </div>
              <div class="flex min-w-0 items-center gap-1.5 text-xs text-muted-foreground">
                <Show when={props.member.handle && props.member.email}>
                  <span
                    title={props.member.email ?? undefined}
                    class="ix-member-email min-w-0 truncate"
                  >
                    {props.member.email}
                  </span>
                  <span class="shrink-0" aria-hidden="true">
                    ·
                  </span>
                </Show>
                <span class="inline-flex shrink-0 items-center gap-1 font-mono">
                  <span title={props.member.actor_id}>{shortId()}</span>
                  <CopyButton
                    size="sm"
                    class="size-6"
                    text={props.member.actor_id}
                    label="Copy actor ID"
                    copiedLabel="Copied"
                    onCopied={() => toast.success("Actor ID copied")}
                  />
                </span>
              </div>
            </>
          )}
        </Show>
      </div>
    </div>
  );
}
