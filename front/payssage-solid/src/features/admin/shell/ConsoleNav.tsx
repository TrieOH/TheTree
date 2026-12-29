import { Link, useLocation } from "@tanstack/solid-router";
import { Sidebar, cn } from "@trieoh/ui-solid";
import { Brand } from "@/shared/ui/Brand";
import { pageOf, walletSections } from "../model/navigation";
import { useConsoleWorkspace } from "../api/useConsoleWorkspace";

type Item = (typeof walletSections)[number]["items"][number];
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
      sections={walletSections}
      collapsed={props.collapsed}
      onCollapsedChange={props.onChange}
      activeId={pageOf(location().pathname)?.id}
      class={cn(
        "bg-card [&_nav]:py-4 [&_nav_h2]:text-xs [&_nav_h2]:tracking-wide",
        props.onNavigate
          ? "h-auto w-full border-0 [&>header]:hidden [&_nav]:px-0 [&_nav]:pt-0"
          : "sticky top-0 h-dvh border-border max-lg:hidden [&>header]:border-border",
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
            p["aria-current"] &&
              "bg-accent/10 font-semibold text-foreground [&>svg]:text-ink",
          )}
        >
          {p.children}
        </Link>
      )}
    />
  );
}
