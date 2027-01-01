import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { Callout, InputLabel, toast } from "@trieoh/ui-solid";
import Wallet from "~icons/lucide/wallet";
import { untrack } from "solid-js";
import { filled } from "@/shared/lib/forms";
import { useWalletForm } from "../api";

export function CreateWalletDialog(props: {
  account: string;
  org?: string;
  close: () => void;
}) {
  const form = useWalletForm(
    untrack(() => props.org),
    () => {
      toast.success("Carteira criada.");
      props.close();
    },
  );
  const name = form.field("name");
  return (
    <FormDialog
      title="Nova carteira"
      description={`Criar em ${props.account}`}
      icon={<Wallet />}
      submitLabel="Criar carteira"
      pendingLabel="Criando…"
      pending={form.saving()}
      error={form.failure()}
      disabled={!filled(form.value("name"))}
      close={props.close}
      onSubmit={() => void form.submit()}
    >
      <InputLabel
        {...accessInput}
        label="Nome da carteira"
        placeholder="Ex.: Loja online"
        required
        disabled={form.saving()}
        {...name}
      />
      <Callout shape="soft">
        A carteira começa em produção e pode receber pagamentos reais.
      </Callout>
    </FormDialog>
  );
}
