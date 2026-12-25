import { useQuery } from "@trieoh/front-core-solid";
import { resolveStorageUrl } from "@trieoh/front-core/storage/url";
import { listListedProjects } from "@trieoh/identityx-api";
import { Avatar, type ComboboxOption } from "@trieoh/ui-solid";
import { createMemo, createSignal, onCleanup } from "solid-js";
import Globe from "~icons/lucide/globe";
import { AccessSelect } from "@/features/admin/shell/AccessFields";
import { shortId } from "../model/actor";

const UUID =
  /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const WEBSITE = /^(https?:\/\/)?[^\s/@]+\.[^\s/@]{2,}(\/\S*)?$/i;

/** What is being reported: a project by its id, or any website address. */
export const reportTarget = (value: string) =>
  UUID.test(value) ? { project_id: value } : { website: value };

/** Finds a listed project by name, or takes the address of any website. */
export function ReportTargetSelect(props: {
  value: string;
  onChange: (value: string) => void;
}) {
  const [typed, setTyped] = createSignal("");
  const [term, setTerm] = createSignal("");
  const [chosen, setChosen] = createSignal<ComboboxOption>();
  let timer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(timer));

  const projects = useQuery(() => ({
    queryKey: ["report-projects", term()] as const,
    queryFn: async ({ signal }: { signal: AbortSignal }) => {
      const result = await listListedProjects(
        { q: term().slice(0, 100) || undefined, limit: 20 },
        { signal },
      );
      return result.status === 200 ? result.data.items : [];
    },
  }));
  const logos = createMemo(
    () => new Map(projects().data?.map((item) => [item.id, item.logo_url])),
  );

  const options = createMemo((): ComboboxOption[] => {
    const text = typed().trim();
    const found: ComboboxOption[] = (projects().data ?? []).map((item) => ({
      value: item.id,
      label: item.name,
      description: item.domain ?? shortId(item.id),
      // The directory also matches descriptions, which aren't shown here.
      keywords: `${item.id} ${term()}`,
    }));
    if (UUID.test(text) && !found.some((item) => item.value === text))
      found.push({
        value: text,
        label: `Project ${shortId(text)}`,
        description: "Report by project ID",
        keywords: text,
      });
    else if (WEBSITE.test(text))
      found.push({
        value: text,
        label: text,
        description: "Report this website",
      });
    const kept = chosen();
    return kept && !found.some((item) => item.value === kept.value)
      ? [kept, ...found]
      : found;
  });

  const search = (text: string) => {
    setTyped(text);
    clearTimeout(timer);
    timer = setTimeout(() => setTerm(text.trim()), 300);
  };

  return (
    <AccessSelect
      caption="Project or website"
      aria-label="Project or website"
      placeholder="Choose what to report"
      searchable
      searchPlaceholder="Project name or website address"
      emptyMessage="No project found. Type the website address, like shop.example.com."
      loading={typed().trim() !== term() || projects().isFetching}
      loadingMessage="Searching…"
      describeSelected
      value={props.value}
      options={options()}
      onSearch={search}
      onChange={(value) => {
        setChosen(options().find((item) => item.value === value));
        props.onChange(value);
      }}
      renderLeading={(option) =>
        UUID.test(option.value) ? (
          <Avatar
            name={option.label}
            src={resolveStorageUrl(logos().get(option.value)) || undefined}
            class="size-6 rounded-md border border-accent/25 bg-background text-[10px] text-accent"
          />
        ) : (
          <span class="grid size-6 place-items-center rounded-md border border-border bg-background text-muted-foreground">
            <Globe class="size-3.5" aria-hidden="true" />
          </span>
        )
      }
    />
  );
}
