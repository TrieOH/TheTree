import { Schema } from "effect";
import {
  accountSecurityPath,
  createdKey,
  keyList,
  type accountRequest,
} from "@/features/auths/lib/account-security";

type RequestBody = typeof accountRequest.Type;

async function send(body: RequestBody) {
  const response = await fetch(accountSecurityPath, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw new Error(body.action);
  return response;
}

const decodeList = Schema.decodeUnknownSync(keyList);
const decodeCreated = Schema.decodeUnknownSync(createdKey);

export const accountSecurity = {
  async changePassword(current: string, next: string, revokeKeys: boolean) {
    await send({
      action: "password",
      current_password: current,
      new_password: next,
      revoke_api_keys: revokeKeys,
    });
  },
  async listKeys() {
    const response = await send({ action: "list" });
    return decodeList(await response.json()).items;
  },
  async createKey(name: string) {
    const response = await send({ action: "create", name });
    return decodeCreated(await response.json()).raw_key;
  },
  async revokeKey(id: string) {
    await send({ action: "revoke", id });
  },
};
