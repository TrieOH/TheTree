import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { StorageModerationError } from "@trieoh/front-core/storage/profile-upload";
import { Callout, InputLabel } from "@trieoh/ui-solid";
import { createSignal, Show, untrack } from "solid-js";
import UserPen from "~icons/lucide/user-pen";
import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { httpStatus } from "@/shared/lib/api-response";
import { act, ask } from "@/shared/lib/act";
import { useSaveProfile, type useAccountProfile } from "../api/profile";
import { PhotoField, type PhotoChange } from "./PhotoField";

function saveProblem(cause: unknown) {
  if (cause instanceof StorageModerationError)
    return "Esta foto não foi aceita. Escolha outra.";
  return httpStatus(cause) === 400
    ? "O nome não foi aceito. Mude e tente de novo."
    : "Não foi possível salvar. Tente de novo.";
}

export function ProfileEditor(props: {
  profile: ReturnType<typeof useAccountProfile>;
  email: string;
  close: () => void;
}) {
  const before = untrack(() => props.profile.name());
  const [name, setName] = createSignal(before);
  const [photo, setPhoto] = createSignal<PhotoChange>();
  const save = useSaveProfile(() => props.profile.query().data);
  const pending = () => save.result().isPending;
  const [error, setError] = createSignal("");
  const changed = () => name().trim() !== before || photo() !== undefined;
  async function submit() {
    if (!changed()) return;
    setError("");
    await act(
      ask(
        () => save.mutateAsync({ name: name(), photo: photo() }),
        saveProblem,
      ),
      { done: "Perfil atualizado.", after: props.close, onProblem: setError },
    );
  }
  return (
    <FormDialog
      title="Editar perfil"
      description="Seu nome e foto no Payssage."
      icon={<UserPen />}
      submitLabel="Salvar alterações"
      pendingLabel="Salvando…"
      pending={pending()}
      disabled={!changed()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <PhotoField
        name={name().trim() || props.email}
        saved={
          resolveStorageUrl(props.profile.query().data?.pfp_url) || undefined
        }
        value={photo()}
        disabled={pending()}
        onChange={(next) => {
          setPhoto(next);
          setError("");
        }}
        onReject={setError}
      />
      <InputLabel
        {...accessInput}
        label="Nome de exibição"
        autocomplete="name"
        hint="Sem um nome, aparece o seu e-mail."
        value={name()}
        disabled={pending()}
        onInput={(event) => {
          setName(event.currentTarget.value);
          setError("");
        }}
      />
      <Show when={error()}>
        <Callout tone="destructive" shape="soft">
          <span role="alert">{error()}</span>
        </Callout>
      </Show>
    </FormDialog>
  );
}
