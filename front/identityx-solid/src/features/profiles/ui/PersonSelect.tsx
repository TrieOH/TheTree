import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { Avatar } from "@trieoh/ui-solid";
import { createMemo } from "solid-js";
import { AccessSelect } from "@/features/admin/shell/AccessFields";
import { shortId } from "@/features/projects/model/actor";

export interface Person {
  id: string;
  name: string;
  email?: string | null;
  photo?: string | null;
}

/** Picks an account by name, @handle, email or ID, so nobody has to know the ID. */
export function PersonSelect(props: {
  caption: string;
  placeholder: string;
  people: readonly Person[];
  value: string;
  onChange: (id: string) => void;
  /** Called as the person types, to look beyond `people`. */
  onSearch?: (query: string) => void;
  loading?: boolean;
  emptyMessage: string;
}) {
  const byId = createMemo(
    () => new Map(props.people.map((person) => [person.id, person])),
  );
  return (
    <AccessSelect
      caption={props.caption}
      aria-label={props.caption}
      placeholder={props.placeholder}
      searchable
      searchPlaceholder="Name, @handle, email or ID"
      emptyMessage={props.emptyMessage}
      loading={props.loading}
      loadingMessage="Searching…"
      limit={50}
      limitMessage="Type to find more people."
      describeSelected
      value={props.value}
      onChange={props.onChange}
      onSearch={props.onSearch}
      options={props.people.map((person) => ({
        value: person.id,
        label: person.name,
        description:
          person.email && person.email !== person.name
            ? person.email
            : shortId(person.id),
        keywords: `@${person.name} ${person.id}`,
      }))}
      renderLeading={(option) => (
        <Avatar
          name={option.label}
          src={resolveStorageUrl(byId().get(option.value)?.photo) || undefined}
          class="size-6 rounded-full border border-accent/25 bg-background text-[10px] text-accent"
        />
      )}
    />
  );
}
