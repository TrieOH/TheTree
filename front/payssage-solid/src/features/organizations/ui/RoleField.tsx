import { AccessSelect } from "@/features/admin/shell/AccessFields";
import {
  invitationRoles,
  roleHints,
  roles,
  type InvitationRole,
} from "../model/organization";

/** Picks what someone may do in an organization, and says what that is. */
export const RoleField = (props: {
  value: InvitationRole;
  disabled: boolean;
  onChange: (role: InvitationRole) => void;
}) => (
  <div class="grid gap-1.5">
    <AccessSelect
      caption="Permissão"
      value={props.value}
      searchable={false}
      disabled={props.disabled}
      options={invitationRoles.map((value) => ({
        value,
        label: roles[value],
      }))}
      onChange={(value) =>
        props.onChange(invitationRoles.find((r) => r === value) ?? "member")
      }
    />
    <p class="text-xs text-muted-foreground" aria-live="polite">
      {roleHints[props.value]}
    </p>
  </div>
);
