import {
  createContext,
  createEffect,
  createSignal,
  useContext,
  type ParentProps,
} from "solid-js";
import { Console } from "./Console";

export type AdminShellState = {
  activeId: string;
  organization?: string;
};

type AdminShellSetter = (state: AdminShellState) => void;

const AdminShellContext = createContext<AdminShellSetter>();

export function AdminShell(props: ParentProps) {
  const [state, setState] = createSignal<AdminShellState>({ activeId: "" });

  return (
    <AdminShellContext value={setState}>
      <Console {...state()}>{props.children}</Console>
    </AdminShellContext>
  );
}

export function useAdminShell(state: () => AdminShellState) {
  const setState = useContext(AdminShellContext);
  createEffect(state, (next) => {
    setState?.(next);
  });
}
