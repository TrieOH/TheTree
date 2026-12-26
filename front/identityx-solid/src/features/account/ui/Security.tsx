import { postLogoutAll } from "@trieoh/identityx-api";
import { auditKeys, fetchMyAuditLog } from "@/features/audit/api";
import { AuditLogSection } from "@/features/audit/ui/AuditLogSection";
import { Button, toast } from "@trieoh/ui-solid";
import { signedOut } from "../api/session";
import { SettingRow } from "./SettingRow";
import { CredentialsSection } from "./security/CredentialsSection";
import { LinkedLogins } from "./security/LinkedLogins";
import Monitor from "~icons/lucide/monitor";

async function logoutAll() {
  if (!confirm("Sign out of all devices?")) return;
  await postLogoutAll();
  signedOut();
}

export function Security() {
  return (
    <>
      <CredentialsSection />
      <LinkedLogins />
      <SettingRow
        wrap
        icon={<Monitor class="size-5" />}
        title="Active sessions"
        description="End all sessions, including this one."
      >
        <Button
          variant="outline"
          class="max-sm:w-full"
          onClick={() =>
            void logoutAll().catch(() => toast.error("Could not end sessions."))
          }
        >
          Sign out everywhere
        </Button>
      </SettingRow>
      <AuditLogSection
        title="Account activity"
        description="Recent security events on your account."
        queryKey={auditKeys.my()}
        fetcher={fetchMyAuditLog}
      />
    </>
  );
}
