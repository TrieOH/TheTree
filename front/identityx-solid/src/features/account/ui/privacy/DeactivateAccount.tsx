import { Skeleton } from "@trieoh/ui-solid";
import { For, Show } from "solid-js";
import { Field, SettingsForm } from "@/features/admin/shell/Settings";
import { useDeactivation } from "../../api/deactivation";
import { SettingRow, SettingRowError } from "../SettingRow";
import Alert from "~icons/lucide/triangle-alert";

export function DeactivateAccount() {
  const {
    personal,
    ownsOrganization,
    ready,
    failed,
    error,
    retry,
    deactivate,
  } = useDeactivation();
  return (
    <Show
      when={ready()}
      fallback={
        <Show
          when={failed()}
          fallback={<Skeleton class="h-20 w-full rounded-2xl" />}
        >
          <SettingRowError
            icon={<Alert class="size-5" />}
            title="Deactivate account"
            what="your projects and organizations"
            error={error()}
            onRetry={retry}
          />
        </Show>
      }
    >
      <Show
        when={!ownsOrganization()}
        fallback={
          <SettingRow
            icon={<Alert class="size-5" />}
            title="Deactivate account"
            description="Transfer ownership of your organizations before deactivating your account."
          />
        }
      >
        <SettingsForm
          title="Deactivate account"
          action="Deactivate account"
          danger
          onSave={deactivate}
        >
          <p>
            Sign in within 30 days to reactivate your account. After that,
            deletion is permanent.
          </p>
          <For each={personal()}>
            {(project) => (
              <Field
                name={project.id}
                label={"Retype “" + project.name + "”"}
                required
              />
            )}
          </For>
        </SettingsForm>
      </Show>
    </Show>
  );
}
