import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { httpStatus } from "@/shared/lib/api-response";
import { InputLabel, toast } from "@trieoh/ui-solid";
import Building from "~icons/lucide/building-2";
import { act, ask } from "@/shared/lib/act";
import { useCreateOrganization } from "../api";
import { organizationSchema, slugHelp } from "../model/organization";
import { createSignal } from "solid-js";
import {
  getFieldErrors,
  type Infer,
} from "@trieoh/front-core-solid/effect-schema";

type Fields = Infer<typeof organizationSchema>;

export function CreateOrganization(props: {
  onCreated: (id: string) => void;
  close: () => void;
}) {
  const create = useCreateOrganization();
  const pending = () => create.result().isPending;
  const [errors, setErrors] = createSignal<Partial<Fields>>({});
  const [name, setName] = createSignal("");
  const [slug, setSlug] = createSignal("");
  async function submit() {
    const input = organizationSchema.safeParse({ name: name(), slug: slug() });
    setErrors(getFieldErrors<Fields>(input));
    if (!input.success) return;
    await act(
      ask(
        () => create.mutateAsync(input.data),
        () => "Não foi possível criar a organização. Tente novamente.",
      ),
      {
        done: "Organização criada.",
        after: ({ id }) => props.onCreated(id),
        onProblem: (text, cause) => {
          if (httpStatus(cause) === 409)
            setErrors({ slug: "Este identificador já está em uso." });
          else toast.error(text);
        },
      },
    );
  }
  return (
    <FormDialog
      title="Nova organização"
      description="Gerencie carteiras em equipe e defina quem pode acessá-las."
      icon={<Building />}
      submitLabel="Criar organização"
      pendingLabel="Criando…"
      pending={pending()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <InputLabel
        {...accessInput}
        label="Nome da organização"
        name="name"
        value={name()}
        onInput={(event) => setName(event.currentTarget.value)}
        placeholder="Ex.: Minha equipe"
        required
        error={errors().name}
        disabled={pending()}
      />
      <InputLabel
        {...accessInput}
        label="Identificador"
        name="slug"
        value={slug()}
        onInput={(event) => setSlug(event.currentTarget.value)}
        placeholder="minha-equipe"
        required
        disabled={pending()}
        error={errors().slug}
        hint={slugHelp}
      />
    </FormDialog>
  );
}
