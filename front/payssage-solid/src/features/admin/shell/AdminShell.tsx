import { createSignal, type ParentProps } from "solid-js";
import { Drawer } from "@trieoh/ui-solid";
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
      <div class="flex min-h-dvh">
        <ConsoleNav collapsed={collapsed()} onChange={setCollapsed} />
        <Drawer side="left" title="Payssage" open={open()} onClose={close}>
          <ConsoleNav onChange={close} onNavigate={close} />
        </Drawer>
        <div class="flex min-w-0 flex-1 flex-col">
          <WorkspaceHeader openMenu={() => setOpen(true)} />
          <main
            id="main-content"
            tabindex={-1}
            class="flex-1 scroll-mt-16 outline-none"
          >
            {props.children}
          </main>
        </div>
      </div>
    </WorkspaceContext>
  );
}
