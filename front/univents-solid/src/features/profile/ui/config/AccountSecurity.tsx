import { Button, Checkbox, CopyButton, InputLabel } from "@trieoh/ui-solid";
import { createSignal, For, Show } from "solid-js";
import { toast } from "@/shared/ui/toast";

import type { KeyInfo } from "@/features/auths/lib/account-security";
import { accountSecurity } from "../../api/account-security";

interface FormProps {
  busy: boolean;
  run: (task: () => Promise<void>, error: string) => Promise<void>;
}

export function AccountSecurity() {
  const [busy, setBusy] = createSignal(false);
  async function run(task: () => Promise<void>, error: string) {
    if (busy()) return;
    setBusy(true);
    try {
      await task();
    } catch {
      toast.error(error);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div class="space-y-5 py-2 text-sm">
      <PasswordForm busy={busy()} run={run} />
      <ApiKeys busy={busy()} run={run} />
    </div>
  );
}

function PasswordForm(props: FormProps) {
  const [revokeKeys, setRevokeKeys] = createSignal(false);

  function changePassword(form: HTMLFormElement) {
    const data = new FormData(form);
    if (data.get("new_password") !== data.get("confirm"))
      return toast.error("As senhas não coincidem.");
    void props.run(async () => {
      await accountSecurity.changePassword(
        String(data.get("current_password") ?? ""),
        String(data.get("new_password") ?? ""),
        data.has("revoke_api_keys"),
      );
      window.location.replace("/auth");
    }, "Não foi possível trocar a senha. Confira a senha atual e tente novamente.");
  }

  return (
    <form
      class="space-y-3"
      onSubmit={(e) => {
        e.preventDefault();
        changePassword(e.currentTarget);
      }}
    >
      <InputLabel
        variant="outlined-top"
        label="Senha atual"
        required
        type="password"
        autocomplete="current-password"
        name="current_password"
      />
      <InputLabel
        variant="outlined-top"
        label="Nova senha"
        required
        type="password"
        autocomplete="new-password"
        name="new_password"
        minlength={8}
        maxlength={72}
      />
      <InputLabel
        variant="outlined-top"
        label="Confirmar nova senha"
        required
        type="password"
        autocomplete="new-password"
        name="confirm"
      />
      <Checkbox
        variant="plain"
        position="left"
        alignment="start"
        label="Revogar também minhas chaves de API"
        name="revoke_api_keys"
        checked={revokeKeys()}
        onChange={setRevokeKeys}
        disabled={props.busy}
      />
      <p class="text-xs text-muted-foreground">
        A troca encerra suas sessões em todos os dispositivos.
      </p>
      <Button type="submit" disabled={props.busy}>
        Trocar senha
      </Button>
    </form>
  );
}

function ApiKeys(props: FormProps) {
  const [keys, setKeys] = createSignal<readonly KeyInfo[]>();
  const [secret, setSecret] = createSignal("");

  async function load() {
    setKeys(undefined);
    setKeys(await accountSecurity.listKeys());
  }

  function list() {
    void props.run(load, "Não foi possível consultar as chaves.");
  }

  function create(form: HTMLFormElement) {
    const name = String(new FormData(form).get("name") ?? "");
    void props.run(async () => {
      setSecret(await accountSecurity.createKey(name));
      form.reset();
      await load();
    }, "Confira a lista de chaves antes de tentar novamente.");
  }

  function revoke(key: KeyInfo) {
    if (
      !window.confirm(`Revogar definitivamente a chave ${key.display_prefix}?`)
    )
      return;
    void props.run(async () => {
      await accountSecurity.revokeKey(key.id);
      toast.success("Chave revogada.");
      await load();
    }, "Não foi possível confirmar a revogação. Atualize a lista.");
  }

  return (
    <section
      class="space-y-3 border-t border-border pt-4"
      aria-busy={props.busy ? "true" : "false"}
    >
      <h3 class="font-semibold">Chaves de API</h3>
      <Button variant="outline" disabled={props.busy} onClick={list}>
        Ver minhas chaves
      </Button>
      <Show when={secret()}>
        <div
          class="space-y-2 rounded-md border border-border p-3"
          role="status"
        >
          <p>Copie sua chave agora. Ela só será exibida uma vez.</p>
          <code class="block break-all">{secret()}</code>
          <CopyButton
            text={secret()}
            label="Copiar chave"
            copiedLabel="Copiada"
          />
          <Button variant="ghost" onClick={() => setSecret("")}>
            Já salvei
          </Button>
        </div>
      </Show>
      <Show when={keys()}>
        <For each={keys()} fallback={<p>Nenhuma chave encontrada.</p>}>
          {(key) => (
            <div class="space-y-1 rounded-md border border-border p-3">
              <p class="break-all font-medium">{key.name}</p>
              <code class="block break-all text-xs">{key.display_prefix}</code>
              {key.revoked_at ? (
                "Revogada"
              ) : key.expires_at && Date.parse(key.expires_at) <= Date.now() ? (
                "Expirada"
              ) : (
                <Button
                  variant="destructive"
                  disabled={props.busy}
                  onClick={() => revoke(key)}
                >
                  Revogar
                </Button>
              )}
            </div>
          )}
        </For>
        <Show when={!secret()}>
          <form
            class="space-y-2"
            onSubmit={(e) => {
              e.preventDefault();
              create(e.currentTarget);
            }}
          >
            <InputLabel
              variant="outlined-top"
              label="Nome da nova chave"
              required
              name="name"
              placeholder="Ex. Integração de inscrições"
            />
            <Button type="submit" disabled={props.busy}>
              Criar chave
            </Button>
          </form>
        </Show>
      </Show>
    </section>
  );
}
