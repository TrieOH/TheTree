import { createFileRoute } from "@tanstack/solid-router";
import { Show, createMemo, createSignal } from "solid-js";
import { loadDelivery } from "@/features/delivery/api";
import { findRelease, laneOf, releaseKey, type Lane } from "@/features/delivery/shipping";
import { Days } from "@/features/delivery/ui/shipping/Days";
import { Live } from "@/features/delivery/ui/shipping/Live";
import { ReleaseDetail } from "@/features/delivery/ui/shipping/ReleaseDetail";

export const Route = createFileRoute("/shipping/")({
  // `?release=identityx/v0.62.4` opens that release.
  validateSearch: (search: Record<string, unknown>): { release?: string } =>
    typeof search.release === "string" ? { release: search.release } : {},
  loader: () => loadDelivery(),
  head: () => ({ meta: [{ title: "Releases · TrieOH dev" }] }),
  component: ReleasesPage,
});

function ReleasesPage() {
  const data = Route.useLoaderData();
  const search = Route.useSearch();
  const [only, setOnly] = createSignal<Lane["id"] | null>(null, { name: "shipping-only" });
  const open = createMemo(
    () => {
      const deploys = data().deploys;
      return (
        findRelease(deploys, search().release) ??
        deploys.find((d) => (only() ? laneOf(d.component)?.id === only() : laneOf(d.component)))
      );
    },
    { name: "shipping-open" },
  );
  let detail: HTMLDivElement | undefined;
  // On a phone the release opens below the fold.
  const reveal = () => {
    if (!window.matchMedia("(max-width: 1023px)").matches) return;
    requestAnimationFrame(() => detail?.scrollIntoView({ behavior: "smooth", block: "start" }));
  };

  return (
    <>
      <h1 class="sr-only">Releases</h1>
      <Live production={data().production} deploys={data().deploys} only={only()} onOnly={setOnly} />
      <Days deploys={data().deploys} only={only()} open={open() ? releaseKey(open()!) : null} onOpen={reveal} />
      <div
        class="scroll-mt-16 px-4 sm:px-8"
        ref={(element) => {
          detail = element;
        }}
      >
        <Show when={open()} fallback={<p class="text-muted-foreground">Nothing has been released yet.</p>}>
          {(deploy) => <ReleaseDetail deploy={deploy()} deploys={data().deploys} runs={data().ci.runs} />}
        </Show>
      </div>
    </>
  );
}
