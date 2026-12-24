import { assertDataResponse } from "@/shared/lib/api-response";
import { getMyDataExport } from "@trieoh/identityx-api";

/** Fetches the account export and saves it as a JSON file. */
export async function downloadAccountData() {
  const r = await getMyDataExport();
  assertDataResponse(r);
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(r.data)], { type: "application/json" }),
  );
  const link = document.createElement("a");
  link.href = url;
  link.download = "identityx-data.json";
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
