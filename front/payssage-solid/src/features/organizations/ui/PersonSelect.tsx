import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { createMemo, untrack } from "solid-js";
import { AccessSelect } from "@/features/admin/shell/AccessFields";
import { usePeople } from "../api/people";
import { roles } from "../model/organization";
import { personName } from "../model/people";
import { NamesMissing } from "./NamesMissing";
import { PersonPhoto } from "./PersonPhoto";

/** Picks someone else of the team, seeing who it is before anything is sent. */
export function PersonSelect(props: {
  org: string;
  caption: string;
  value: string;
  disabled?: boolean;
  onChange: (id: string) => void;
}) {
  const { auth } = useAuth();
  const team = usePeople(() => untrack(() => props.org));
  const others = createMemo(() =>
    team.people().filter((person) => person.id !== auth.profile()?.id),
  );
  return (
    <div class="grid gap-1.5">
      <AccessSelect
        caption={props.caption}
        required
        searchable
        searchPlaceholder="Buscar por nome, e-mail ou ID"
        emptyMessage="Ninguém da equipe encontrado."
        loading={team.loading()}
        loadingMessage="Carregando a equipe…"
        limit={50}
        limitMessage="Digite para encontrar mais pessoas."
        value={props.value}
        disabled={props.disabled}
        onChange={props.onChange}
        options={others().map((person) => ({
          value: person.id,
          label: personName(person),
          description: [person.name && person.email, roles[person.role]]
            .filter(Boolean)
            .join(" · "),
          keywords: person.id,
        }))}
        describeSelected
        renderLeading={(option) => (
          <PersonPhoto
            person={others().find((person) => person.id === option.value)}
            class="size-6 text-[10px]"
          />
        )}
      />
      <NamesMissing team={team} />
    </div>
  );
}
