import type { JSX } from "@solidjs/web";
import { Button, cn } from "@trieoh/ui-solid";
import { createEffect, createMemo, createSignal, For, onSettled, Show, untrack } from "solid-js";
import Plus from "~icons/lucide/plus";
import type { FieldI } from "@/features/fields/model";
import type { StepI } from "../model";
import { StepCard } from "./step-card";

export interface StepCarouselProps {
  steps: StepI[];
  onAddAfter: (positionHint: number) => void;
  onStepClick?: (step: StepI) => void;
  onEditStep?: (step: StepI) => void;
  onMoveStep?: (stepId: string, direction: "left" | "right") => void;
  onAddField?: (step: StepI) => void;
  onEditField?: (field: FieldI) => void;
  onDeleteField?: (field: FieldI) => void;
  onReorderFields?: (step: StepI, fieldIds: string[]) => void;
  fieldsByStepId?: Record<string, FieldI[]>;
  focusedStepId?: string | null;
  focusKey?: number;
}

/** Horizontal pointer travel (px) that counts as a swipe to the next/previous step. */
const SWIPE_THRESHOLD = 50;
/** Pointer travel before a press becomes a swipe (vs. a click). */
const SWIPE_START = 5;
/** How far the card follows the pointer (motion's dragElastic). */
const SWIPE_ELASTIC = 0.2;

const wrap = (index: number, count: number) => ((index % count) + count) % count;

function isTypingTarget(target: EventTarget | null) {
  if (!(target instanceof HTMLElement)) return false;
  return target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName);
}

export function StepCarousel(props: StepCarouselProps) {
  // `page` grows without bound in either direction and wraps onto the steps,
  // so the carousel loops; `direction` picks the side the new card enters from.
  const [page, setPage] = createSignal(0);
  const [direction, setDirection] = createSignal(0);
  const [isDraggingField, setIsDraggingField] = createSignal(false);
  let lastMoveTime = 0;

  const count = () => props.steps.length;
  const activeIndex = () => (count() > 0 ? wrap(page(), count()) : 0);
  const activeStep = () => props.steps[activeIndex()];
  const prevStep = () => props.steps[wrap(activeIndex() - 1, count())];
  const nextStep = () => props.steps[wrap(activeIndex() + 1, count())];
  const showSiblings = () => count() > 1;
  const activeFields = () => props.fieldsByStepId?.[activeStep()?.id ?? ""] ?? [];
  const canMoveLeft = () =>
    count() > 1 && props.steps.some((s) => s.position_hint === activeStep().position_hint - 1);
  const canMoveRight = () =>
    count() > 1 && props.steps.some((s) => s.position_hint === activeStep().position_hint + 1);
  const maxPositionHint = createMemo(() =>
    count() > 0 ? Math.max(...props.steps.map((s) => s.position_hint)) : 0,
  );

  const goTo = (targetPage: number, forcedDirection?: number) => {
    const now = Date.now();
    if (now - lastMoveTime < 200) return;
    lastMoveTime = now;
    const current = page();
    setDirection(forcedDirection ?? (targetPage > current ? 1 : -1));
    setPage(targetPage);
  };

  /** Page offset to reach step `index` the short way round. */
  const nearestDiff = (index: number) => {
    const total = count();
    let diff = index - wrap(page(), total);
    if (diff > total / 2) diff -= total;
    if (diff < -total / 2) diff += total;
    return diff;
  };

  onSettled(() => {
    const handleKeyDown = (event: KeyboardEvent) => {
      if (count() <= 1 || event.defaultPrevented || isTypingTarget(event.target)) return;
      if (event.key === "ArrowLeft") goTo(page() - 1, -1);
      else if (event.key === "ArrowRight") goTo(page() + 1, 1);
    };
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  });

  // Follow `focusedStepId` whenever `focusKey` increments (after a step moves).
  createEffect(
    () => props.focusKey,
    () => untrack(() => {
      const stepId = props.focusedStepId;
      if (!stepId || count() <= 1) return;
      const targetIndex = props.steps.findIndex((s) => s.id === stepId);
      if (targetIndex === -1) return;
      const diff = nearestDiff(targetIndex);
      if (diff === 0) return;
      setDirection(diff > 0 ? 1 : -1);
      setPage(page() + diff);
    }),
  );

  // Swipe (mouse and touch) to change step, like motion's drag="x".
  const [dragX, setDragX] = createSignal(0);
  const [swiping, setSwiping] = createSignal(false);
  let swipe: { pointerId: number; startX: number; startY: number; active: boolean } | null = null;

  const suppressNextClick = () => {
    const stop = (event: MouseEvent) => {
      event.stopPropagation();
      event.preventDefault();
    };
    window.addEventListener("click", stop, { capture: true, once: true });
    setTimeout(() => window.removeEventListener("click", stop, { capture: true }), 0);
  };

  const onSwipeDown: JSX.EventHandler<HTMLDivElement, PointerEvent> = (event) => {
    if (isDraggingField() || swipe) return;
    if (event.pointerType === "mouse" && event.button !== 0) return;
    swipe = { pointerId: event.pointerId, startX: event.clientX, startY: event.clientY, active: false };
  };

  const onSwipeMove: JSX.EventHandler<HTMLDivElement, PointerEvent> = (event) => {
    if (!swipe || event.pointerId !== swipe.pointerId) return;
    const dx = event.clientX - swipe.startX;
    const dy = event.clientY - swipe.startY;
    if (!swipe.active) {
      if (Math.abs(dx) >= SWIPE_START && Math.abs(dx) > Math.abs(dy)) {
        swipe.active = true;
        setSwiping(true);
        event.currentTarget.setPointerCapture(event.pointerId);
      } else if (Math.abs(dy) >= SWIPE_START) {
        swipe = null; // vertical gesture: leave it to the page
        return;
      } else return;
    }
    setDragX(dx * SWIPE_ELASTIC);
  };

  const onSwipeEnd: JSX.EventHandler<HTMLDivElement, PointerEvent> = (event) => {
    if (!swipe || event.pointerId !== swipe.pointerId) return;
    const { active, startX } = swipe;
    swipe = null;
    if (!active) return;
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId);
    }
    setSwiping(false);
    setDragX(0);
    suppressNextClick();
    if (event.type !== "pointerup") return;
    const offset = event.clientX - startX;
    if (offset < -SWIPE_THRESHOLD) goTo(page() + 1, 1);
    else if (offset > SWIPE_THRESHOLD) goTo(page() - 1, -1);
  };

  const activeCard = (cardClass: string) => (
    <StepCard
      step={activeStep()}
      fields={activeFields()}
      active
      onClick={() => props.onStepClick?.(activeStep())}
      onEdit={props.onEditStep}
      onMoveLeft={props.onMoveStep ? (s) => props.onMoveStep?.(s.id, "left") : undefined}
      onMoveRight={props.onMoveStep ? (s) => props.onMoveStep?.(s.id, "right") : undefined}
      onAddField={props.onAddField}
      onEditField={props.onEditField}
      onDeleteField={props.onDeleteField}
      onReorderFields={props.onReorderFields}
      onFieldDragChange={setIsDraggingField}
      canMoveLeft={canMoveLeft()}
      canMoveRight={canMoveRight()}
      class={cardClass}
    />
  );

  return (
    <Show
      when={count() > 0}
      fallback={
        <div class="w-full min-h-64 flex items-center justify-center border-2 border-dashed border-border rounded-sm bg-muted/30">
          <Button
            onClick={() => props.onAddAfter(1)}
            variant="ghost"
            class="group flex w-full h-full min-h-64 flex-col items-center justify-center gap-2 text-sm font-medium text-muted-foreground hover:text-primary transition-all"
          >
            <div class="w-10 h-10 rounded-full flex items-center justify-center border border-border bg-background group-hover:border-primary/30 group-hover:bg-primary/5 transition-all">
              <Plus class="size-5" />
            </div>
            Add your first step
          </Button>
        </div>
      }
    >
      <div class="w-full flex flex-col gap-4 select-none">
        <div class="relative w-full min-h-70 overflow-hidden">
          {/* Re-created on every page change so it can play its enter animation. */}
          <For each={[page()]}>
            {() => (
              <CarouselPage direction={direction()}>
                <div
                  onPointerDown={onSwipeDown}
                  onPointerMove={onSwipeMove}
                  onPointerUp={onSwipeEnd}
                  onPointerCancel={onSwipeEnd}
                  class={cn(
                    "flex items-start justify-center w-full touch-pan-y",
                    isDraggingField() ? "" : "cursor-grab active:cursor-grabbing",
                    !swiping() && "transition-transform duration-300 ease-out",
                  )}
                  style={{ transform: `translate3d(${dragX()}px, 0, 0)` }}
                >
                  <Show
                    when={showSiblings()}
                    fallback={<div class="w-full max-w-lg px-4">{activeCard("shadow-lg")}</div>}
                  >
                    {/* Mobile: show only active step */}
                    <div class="sm:hidden w-full px-4">{activeCard("shadow-xl")}</div>

                    {/* Desktop */}
                    <div class="hidden sm:flex items-center justify-center gap-1 w-full">
                      <div
                        class="shrink-0 w-[18%] opacity-40 hover:opacity-70 transition-opacity cursor-pointer scale-[0.70]"
                        onClick={() => goTo(page() - 1, -1)}
                      >
                        <StepCard step={prevStep()} active={false} class="pointer-events-none" />
                      </div>

                      <div class="shrink-0 w-[56%] min-w-0">{activeCard("shadow-xl")}</div>

                      <div
                        class="shrink-0 w-[18%] opacity-40 hover:opacity-70 transition-opacity cursor-pointer scale-[0.70]"
                        onClick={() => goTo(page() + 1, 1)}
                      >
                        <StepCard step={nextStep()} active={false} class="pointer-events-none" />
                      </div>
                    </div>
                  </Show>
                </div>
              </CarouselPage>
            )}
          </For>
        </div>

        {/* Pagination dots */}
        <Show when={showSiblings()}>
          <div class="flex justify-center gap-2" aria-hidden="true">
            <For each={props.steps}>
              {(step, i) => (
                <button
                  type="button"
                  tabindex={-1}
                  aria-label={`Go to ${step.title}`}
                  onClick={() => goTo(page() + nearestDiff(i()))}
                  class={cn(
                    "h-1 rounded-full transition-all duration-300",
                    i() === activeIndex()
                      ? "bg-primary w-8"
                      : "bg-muted-foreground/20 hover:bg-muted-foreground/40 w-2",
                  )}
                />
              )}
            </For>
          </div>
        </Show>

        {/* Add step button at the end */}
        <div class="flex justify-center">
          <Button
            variant="ghost"
            onClick={() => props.onAddAfter(maxPositionHint() + 1)}
            class={cn(
              "group flex items-center gap-2 px-4 py-2 rounded-xs",
              "border border-dashed border-border bg-transparent text-muted-foreground",
              "transition-all duration-150",
              "hover:border-primary/40 hover:text-primary hover:bg-primary/5",
              "cursor-pointer",
            )}
          >
            <Plus class="size-3.5" />
            <span class="text-xs font-medium">Add Step</span>
          </Button>
        </div>
      </div>
    </Show>
  );
}

/**
 * One carousel page. On mount it slides in from the side given by `direction`
 * (0 = no animation, e.g. the first render), approximating the React version's
 * motion spring. The leaving page is removed at once (no exit animation).
 */
function CarouselPage(props: { direction: number; children: JSX.Element }) {
  let el: HTMLDivElement | undefined;

  onSettled(() => {
    const dir = props.direction;
    if (!el || dir === 0 || window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    const animation = el.animate(
      [
        { transform: `translateX(${dir > 0 ? "60%" : "-60%"}) scale(0.9)`, opacity: 0 },
        { transform: "translateX(0) scale(1)", opacity: 1 },
      ],
      { duration: 320, easing: "cubic-bezier(0.22, 1, 0.36, 1)" },
    );
    return () => animation.cancel();
  });

  return (
    <div ref={(element) => (el = element)} class="w-full">
      {props.children}
    </div>
  );
}
