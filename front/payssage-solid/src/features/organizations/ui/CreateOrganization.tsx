import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { InputLabel, toast } from "@trieoh/ui-solid";
import Building from "~icons/lucide/building-2";
import { useOrganizationForm } from "../api";
import { slugHelp } from "../model/organization";

export function CreateOrganization(props: {
  onCreated: (id: string) => void;
  close: () => void;
}) {
  const form = useOrganizationForm((id) => {
    toast.success("Organização criada.");
    props.onCreated(id);
  });
  const name = form.field("name");
  const slug = form.field("slug");
  return (
    <FormDialog
      title="Nova organização"
      description="Gerencie carteiras em equipe e defina quem pode acessá-las."
      icon={<Building />}
      submitLabel="Criar organização"
      pendingLabel="Criando…"
      pending={form.saving()}
      error={form.failure()}
      close={props.close}
      onSubmit={() => void form.submit()}
    >
      <InputLabel
        {...accessInput}
        label="Nome da organização"
        placeholder="Ex.: Minha equipe"
        required
        disabled={form.saving()}
        {...name}
      />
      <InputLabel
        {...accessInput}
        label="Identificador"
        placeholder="minha-equipe"
        required
        disabled={form.saving()}
        hint={slugHelp}
        {...slug}
      />
    </FormDialog>
  );
}
