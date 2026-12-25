import { Link } from "@tanstack/solid-router";
import { Skeleton } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { useAccountProfile } from "../../api/profile";
import { SettingRowError } from "../SettingRow";
import { SettingToggle } from "../SettingToggle";
import Eye from "~icons/lucide/eye";

export function ProfileVisibility() {
  const { query, setVisibility } = useAccountProfile();
  return (
    <Show
      when={query().data}
      fallback={
        <Show
          when={query().isError}
          fallback={<Skeleton class="h-20 w-full rounded-2xl" />}
        >
          <SettingRowError
            icon={<Eye class="size-5" />}
            title="Public profile"
            what="this setting"
            error={query().error}
            onRetry={() => void query().refetch()}
          />
        </Show>
      }
    >
      {(data) => (
        <SettingToggle
          icon={<Eye class="size-5" />}
          title="Public profile"
          description={(on) =>
            on
              ? "Anyone with your link can view your profile."
              : "Your profile is hidden from the public."
          }
          link={
            <Show when={data().visibility === "public" && data().handle}>
              {(handle) => (
                <Link
                  to="/user/$handle"
                  params={{ handle: handle() }}
                  class="text-xs text-accent hover:underline"
                >
                  View public profile ↗
                </Link>
              )}
            </Show>
          }
          checked={data().visibility === "public"}
          onChange={setVisibility}
        />
      )}
    </Show>
  );
}
