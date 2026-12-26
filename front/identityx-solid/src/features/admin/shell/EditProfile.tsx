import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { Dialog } from "@trieoh/ui-solid";
import { Show } from "solid-js";
import { useAccountProfile } from "@/features/account/api/profile";
import { LoadError } from "./LoadError";
import { ProfileEditorDialog } from "./ProfileEditorDialog";

/** The signed-in person's profile editor, loading the profile first if needed. */
export function EditProfile(props: { close: () => void }) {
  const { auth } = useAuth();
  const { query, updated } = useAccountProfile();
  return (
    <Show when={auth.profile()} keyed>
      {(actor) => (
        <Show
          when={query().data}
          keyed
          fallback={
            <Dialog open title="Edit profile" onOpenChange={props.close}>
              <Show
                when={query().isError}
                fallback={<p role="status">Loading profile…</p>}
              >
                <LoadError
                  variant="plain"
                  class="py-4"
                  what="your profile"
                  error={query().error}
                  onRetry={() => void query().refetch()}
                />
              </Show>
            </Dialog>
          }
        >
          {(data) => (
            <ProfileEditorDialog
              data={data}
              actorId={actor.id}
              close={props.close}
              saved={updated}
            />
          )}
        </Show>
      )}
    </Show>
  );
}
