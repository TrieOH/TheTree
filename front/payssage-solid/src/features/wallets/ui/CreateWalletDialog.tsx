import { accessInput } from "@/features/admin/shell/AccessFields";
import { FormDialog } from "@/features/admin/shell/FormDialog";
import { InputLabel, Callout } from "@trieoh/ui-solid";
import Wallet from "~icons/lucide/wallet";
import { createSignal } from "solid-js";
import { httpStatus } from "@/shared/lib/api-response";
import { act, ask } from "@/shared/lib/act";
import { useCreateWallet } from "../api";
import { walletInput } from "../model/wallet";

function createProblem(cause: unknown) {
  const status = httpStatus(cause);
  if (status === 409) return "Já existe uma carteira com esse nome.";
  return status === 403
    ? "Você não tem permissão para criar carteiras nesta organização."
    : "Não foi possível criar a carteira. Tente novamente.";
}

export function CreateWalletDialog(props: {
  account: string;
  org?: string;
  close: () => void;
}) {
  const create = useCreateWallet();
  const pending = () => create.result().isPending;
  const [name, setName] = createSignal("");
  const [error, setError] = createSignal("");
  async function submit() {
    const input = walletInput(name(), props.org);
    if (!input) return setError("Informe o nome da carteira.");
    setError("");
    await act(
      ask(() => create.mutateAsync(input), createProblem),
      {
        done: "Carteira criada.",
        after: props.close,
        onProblem: setError,
      },
    );
  }
  return (
    <FormDialog
      title="Nova carteira"
      description={`Criar em ${props.account}`}
      icon={<Wallet />}
      submitLabel="Criar carteira"
      pendingLabel="Criando…"
      pending={pending()}
      disabled={!name().trim()}
      close={props.close}
      onSubmit={() => void submit()}
    >
      <InputLabel
        {...accessInput}
        label="Nome da carteira"
        value={name()}
        name="name"
        placeholder="Ex.: Loja online"
        required
        disabled={pending()}
        error={error()}
        onInput={(event) => {
          setName(event.currentTarget.value);
          setError("");
        }}
      />
      <Callout shape="soft">
        A carteira começa em produção e pode receber pagamentos reais.
      </Callout>
    </FormDialog>
  );
}
