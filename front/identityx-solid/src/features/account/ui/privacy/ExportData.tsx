import { Button, toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { downloadAccountData } from "../../api/data-export";
import { SettingRow } from "../SettingRow";
import Download from "~icons/lucide/download";

export function ExportData() {
  const [downloading, setDownloading] = createSignal(false);
  async function download() {
    if (downloading()) return;
    setDownloading(true);
    try {
      await downloadAccountData();
    } catch {
      toast.error("Could not download account data.");
    } finally {
      setDownloading(false);
    }
  }
  return (
    <SettingRow
      wrap
      icon={<Download class="size-5" />}
      title="Export my data"
      description="Includes your profile, linked logins, memberships, accepted terms and notifications."
    >
      <Button
        disabled={downloading()}
        variant="outline"
        class="max-sm:w-full"
        onClick={() => void download()}
      >
        {downloading() ? "Preparing…" : "Download JSON"}
      </Button>
    </SettingRow>
  );
}
