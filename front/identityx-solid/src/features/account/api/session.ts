import { clearAuthTokens } from "@trieoh/identityx-sdk-ts";
import { appQueryClient } from "@/shared/lib/query-client";

export function signedOut() {
  clearAuthTokens();
  appQueryClient.clear();
  location.replace("/auth");
}
