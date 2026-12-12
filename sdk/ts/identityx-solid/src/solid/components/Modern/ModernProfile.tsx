import { useAuthUI } from "./Shared/ui";
import { DataView } from "./Shared";
import { createSignal, onSettled, Show } from "solid-js";
import { useAuth } from "../../AuthProvider";
export interface ModernProfileProps {
  actorId?: string;
  projectId?: string;
  schema?: unknown;
  onSuccess?: (message?: string) => Promise<void>;
}
export function ModernProfile(props: ModernProfileProps) {
  const ui = useAuthUI();
  const { auth } = useAuth();
  const [profile, setProfile] = createSignal<{
    success: boolean;
    data?: unknown;
  } | null>(null);
  onSettled(() => {
    if (props.actorId)
      void auth
        .getProjectProfile(props.actorId, props.projectId)
        .then(setProfile);
  });
  return (
    <Show
      when={profile()?.success}
      fallback={
        <p class="text-sm text-muted-foreground">{ui.text.noProfile}</p>
      }
    >
      <DataView data={profile()?.data} />
    </Show>
  );
}
