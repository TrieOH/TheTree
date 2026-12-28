import { createSignal, Show, type ParentProps } from "solid-js";
import { Button, Drawer } from "@trieoh/ui-solid";
import {
  WorkspaceContext,
  createConsoleWorkspace,
} from "../api/useConsoleWorkspace";
import { WorkspaceHeader } from "./WorkspaceHeader";
import { ConsoleNav } from "./ConsoleNav";

export function AdminShell(props: ParentProps) {
  const [collapsed, setCollapsed] = createSignal(false);
  const [open, setOpen] = createSignal(false);
  const close = () => setOpen(false);
  const workspace = createConsoleWorkspace();
  return (
    <WorkspaceContext value={workspace}>
      <div class="flex h-dvh">
        <ConsoleNav collapsed={collapsed()} onChange={setCollapsed} />
        <Drawer side="left" title="Payssage" open={open()} onClose={close}>
          <ConsoleNav onChange={close} onNavigate={close} />
        </Drawer>
        <div class="flex min-w-0 flex-1 flex-col">
          <WorkspaceHeader openMenu={() => setOpen(true)} />
          <main
            id="main-content"
            tabindex={-1}
            class="min-h-0 flex-1 overflow-y-auto"
          >
            <div class="mx-auto max-w-6xl px-5 py-8 sm:px-9 lg:py-12">
              <Show when={workspace.organizations().isError}>
                <div
                  role="alert"
                  class="mb-6 flex flex-wrap items-center gap-3 text-sm"
                >
                  Não foi possível carregar as organizações.
                  <Button
                    size="sm"
                    variant="outline"
                    onClick={() => void workspace.organizations().refetch()}
                  >
                    Tentar novamente
                  </Button>
                </div>
              </Show>
              {props.children}
            </div>
          </main>
        </div>
      </div>
    </WorkspaceContext>
  );
}
