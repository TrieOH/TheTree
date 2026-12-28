import { Link, useLocation } from "@tanstack/solid-router";
import { Sidebar, cn } from "@trieoh/ui-solid";
import { Brand } from "@/shared/ui/Brand";
import { sections } from "../model/navigation";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";

type Item = (typeof sections)[number]["items"][number];
export function ConsoleNav(props: {
  collapsed?: boolean;
  onChange: (collapsed: boolean) => void;
  onNavigate?: () => void;
}) {
  const location = useLocation();
  const workspace = useConsoleWorkspace();
  return (
    <Sidebar<Item>
      title=""
      ariaLabel="Painel Payssage"
      brand={<Brand onClick={props.onNavigate} />}
      collapsedBrand={<img src="/giro.svg" alt="" class="size-6" />}
      sections={sections}
      collapsed={props.collapsed}
      onCollapsedChange={props.onChange}
      activeId={location().pathname.replace(/\/$/, "")}
      class={cn(
        "bg-card [&_nav_h2]:text-xs [&_nav_h2]:tracking-wide",
        props.onNavigate ? "w-full [&>header]:hidden" : "max-lg:hidden",
      )}
      renderItem={(item, p) => (
        <Link
          to={item().id}
          search={workspace.search()}
          onClick={props.onNavigate}
          activeOptions={{ exact: true }}
          aria-current={p["aria-current"]}
          aria-label={p["aria-label"]}
          title={p.title}
          class={cn(
            p.class,
            "min-h-11 gap-3",
            p["aria-current"] && "bg-accent/10 text-ink [&>svg]:text-ink",
          )}
        >
          {p.children}
        </Link>
      )}
    />
  );
}
