import { useMutation, useQueryClient } from "@trieoh/front-core-solid";
import {
  accountAction,
  httpBffTransport,
} from "@trieoh/front-core/auth/bff/client";
import type { PasswordForm } from "../model/security";

/** IdentityX answers with what went wrong, in place of failing. */
async function askIdentity(path: string, body?: Record<string, string>) {
  const result = await httpBffTransport.call<{
    success: boolean;
    code: number;
  }>("request", { target: "identityx", method: "POST", path, body });
  if (!result.success) throw result;
}

export const useChangeEmail = () =>
  useMutation({
    mutationFn: (email: string) =>
      askIdentity("/auth/change-email", { new_email: email.trim() }),
  });

/** For what ends every session, this one included. */
function useEndSessions<Input>(send: (input: Input) => Promise<void>) {
  const client = useQueryClient();
  return useMutation({
    mutationFn: send,
    onSuccess: () => {
      client.clear();
      window.location.replace("/auth");
    },
  });
}
export const useChangePassword = () =>
  useEndSessions(({ current, next }: Omit<PasswordForm, "again">) =>
    askIdentity("/auth/change-password", {
      current_password: current,
      new_password: next,
    }),
  );
export const useLeaveEverywhere = () =>
  useEndSessions<void>(() => askIdentity("/auth/logout-all"));

export const useDataExport = () =>
  useMutation({
    mutationFn: () =>
      accountAction((input) => httpBffTransport.call("request", input), false),
  });
