import type { JSX } from "@solidjs/web";
import { Drawer, cn } from "@trieoh/ui-solid";
import { For, Match, Show, Switch } from "solid-js";
import Calendar from "~icons/lucide/calendar";
import Clock from "~icons/lucide/clock";
import FileText from "~icons/lucide/file-text";
import Hash from "~icons/lucide/hash";
import Link2 from "~icons/lucide/link-2";
import List from "~icons/lucide/list";
import Mail from "~icons/lucide/mail";
import Phone from "~icons/lucide/phone";
import Star from "~icons/lucide/star";
import ToggleLeft from "~icons/lucide/toggle-left";
import User from "~icons/lucide/user";
import type { FieldTypeI } from "@/features/fields/model";
import type { FullFieldI, FullFormI } from "../model";

export interface SubmissionDetailProps {
  fullForm: FullFormI;
  responder: string | null;
  onClose: () => void;
}

/** The responder's answer to a field as text (answers are arbitrary JSON). */
function getFieldAnswer(field: FullFieldI, responder: string): string | null {
  const raw = field.answers?.find((a) => a.responder === responder)?.answer
    .answer;
  // Answers are `{ value }` objects; older rows may hold the bare value.
  const answer =
    raw && typeof raw === "object" && !Array.isArray(raw) && "value" in raw
      ? raw.value
      : raw;
  if (answer === undefined || answer === null) return null;
  if (Array.isArray(answer)) return answer.map(String).join(", ");
  return typeof answer === "string" ? answer : JSON.stringify(answer);
}

const typeIcons: Partial<Record<FieldTypeI, typeof FileText>> = {
  string: FileText,
  email: Mail,
  int: Hash,
  float: Hash,
  bool: ToggleLeft,
  date: Calendar,
  time: Clock,
  datetime: Calendar,
  select: List,
  file: FileText,
  phone: Phone,
  url: Link2,
};

const linkClass =
  "text-sm text-secondary hover:text-primary transition-colors underline decoration-secondary/30 underline-offset-4";

function FieldValue(props: { type: FieldTypeI; value: string }): JSX.Element {
  const int = () => parseInt(props.value, 10);
  const float = () => parseFloat(props.value);
  const bool = () =>
    props.value.toLowerCase() === "true" || props.value === "1";

  return (
    <Switch
      fallback={
        <span class="text-sm text-foreground whitespace-pre-wrap">
          {props.value}
        </span>
      }
    >
      <Match when={props.value === ""}>
        <span class="text-sm text-muted-foreground italic">No response</span>
      </Match>
      <Match when={props.type === "int"}>
        <Switch fallback={<span class="text-sm text-foreground">{int()}</span>}>
          <Match when={Number.isNaN(int())}>
            <span class="text-sm text-foreground">{props.value}</span>
          </Match>
          {/* 1-5 reads as a rating. */}
          <Match when={int() >= 1 && int() <= 5}>
            <div class="flex items-center gap-1">
              <For each={[0, 1, 2, 3, 4]}>
                {(i) => (
                  <Star
                    class={cn(
                      "w-4 h-4",
                      i < int() ? "text-accent fill-accent" : "text-muted",
                    )}
                  />
                )}
              </For>
              <span class="ml-2 text-sm font-medium text-foreground">
                {int()}/5
              </span>
            </div>
          </Match>
        </Switch>
      </Match>
      <Match when={props.type === "float"}>
        <span class="text-sm text-foreground">
          {Number.isNaN(float()) ? props.value : float().toFixed(2)}
        </span>
      </Match>
      <Match when={props.type === "bool"}>
        <span
          class={cn(
            "inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-bold uppercase tracking-wider",
            bool()
              ? "bg-primary/10 text-primary"
              : "bg-destructive/10 text-destructive",
          )}
        >
          {bool() ? "Yes" : "No"}
        </span>
      </Match>
      <Match when={props.type === "email"}>
        <a href={`mailto:${props.value}`} class={linkClass}>
          {props.value}
        </a>
      </Match>
      <Match when={props.type === "url"}>
        <a
          href={props.value}
          target="_blank"
          rel="noopener noreferrer"
          class={cn(linkClass, "break-all")}
        >
          {props.value}
        </a>
      </Match>
      <Match when={props.type === "phone"}>
        <a href={`tel:${props.value}`} class={linkClass}>
          {props.value}
        </a>
      </Match>
      <Match when={props.type === "date"}>
        <span class="text-sm text-foreground tabular-nums">
          {new Date(props.value).toLocaleDateString()}
        </span>
      </Match>
      <Match when={props.type === "datetime"}>
        <span class="text-sm text-foreground tabular-nums">
          {new Date(props.value).toLocaleString()}
        </span>
      </Match>
      <Match when={props.type === "time"}>
        <span class="text-sm text-foreground tabular-nums">{props.value}</span>
      </Match>
    </Switch>
  );
}

export function SubmissionDetail(props: SubmissionDetailProps) {
  const answers = () => {
    const responder = props.responder;
    if (!responder) return [];
    return props.fullForm.steps
      .flatMap((s) => s.fields ?? [])
      .flatMap((f) => f.answers ?? [])
      .filter((a) => a.responder === responder);
  };

  const completedAt = () => {
    const list = answers();
    if (list.length === 0) return null;
    return new Date(
      Math.max(...list.map((a) => new Date(a.answer.answered_at).getTime())),
    );
  };

  return (
    <Drawer
      open={!!props.responder}
      onClose={() => props.onClose()}
      side="right"
      class="w-full max-w-full sm:w-[32rem] sm:max-w-[90vw] sm:p-6"
      title={
        <span class="block space-y-1">
          <span class="block text-xl font-bold tracking-tight">
            Submission Review
          </span>
          <span class="block text-sm font-medium text-muted-foreground">
            {props.responder
              ? `Response from ${props.responder.split("@")[0]}`
              : ""}
          </span>
        </span>
      }
    >
      <Show when={props.responder}>
        {(responder) => (
          <div class="py-2 space-y-8">
            {/* Metadata Stack */}
            <div class="flex flex-col gap-3 pb-8 border-b border-border/60">
              <div class="flex items-center gap-3 p-4 rounded-lg bg-muted/40 border border-border/40">
                <div class="p-2.5 bg-primary/10 text-primary rounded-lg">
                  <User class="w-5 h-5" />
                </div>
                <div class="min-w-0">
                  <div class="text-[10px] font-bold text-muted-foreground uppercase tracking-widest">
                    Respondent
                  </div>
                  <div class="text-sm font-semibold text-foreground truncate">
                    {responder()}
                  </div>
                </div>
              </div>
              <div class="flex items-center gap-3 p-4 rounded-lg bg-muted/40 border border-border/40">
                <div class="p-2.5 bg-accent/10 text-accent rounded-lg">
                  <Clock class="w-5 h-5" />
                </div>
                <div class="min-w-0">
                  <div class="text-[10px] font-bold text-muted-foreground uppercase tracking-widest">
                    Submitted At
                  </div>
                  <div class="text-sm font-semibold text-foreground tabular-nums">
                    {completedAt()?.toLocaleString(undefined, {
                      month: "short",
                      day: "numeric",
                      year: "numeric",
                      hour: "2-digit",
                      minute: "2-digit",
                    }) ?? "—"}
                  </div>
                </div>
              </div>
            </div>

            {/* Form Content */}
            <For each={props.fullForm.steps}>
              {(fullStep, stepIdx) => {
                const stepAnswers = () =>
                  (fullStep.fields ?? []).map((f) => ({
                    field: f.field,
                    value: getFieldAnswer(f, responder()),
                  }));
                const hasAnyAnswer = () =>
                  stepAnswers().some((a) => a.value !== null && a.value !== "");

                return (
                  <Show when={hasAnyAnswer()}>
                    <div class="space-y-6">
                      <div class="flex items-center gap-4">
                        <div class="flex items-center justify-center shrink-0 w-10 h-10 rounded-full bg-primary text-primary-foreground text-sm font-bold shadow-sm">
                          {stepIdx() + 1}
                        </div>
                        <div class="min-w-0">
                          <h3 class="text-base font-bold text-foreground leading-tight truncate">
                            {fullStep.step.title}
                          </h3>
                          <Show when={fullStep.step.description}>
                            <p class="text-xs text-muted-foreground mt-0.5 line-clamp-1">
                              {fullStep.step.description}
                            </p>
                          </Show>
                        </div>
                      </div>

                      <div class="sm:ml-14 space-y-4">
                        <For each={stepAnswers()}>
                          {(answer) => {
                            const TypeIcon =
                              typeIcons[answer.field.type] ?? FileText;
                            return (
                              <div class="group bg-card hover:bg-accent/5 rounded-xl p-5 border border-border/60 hover:border-accent/30 transition-all shadow-sm">
                                <div class="flex items-start justify-between gap-4 mb-2">
                                  <span class="text-sm font-bold text-foreground leading-snug">
                                    {answer.field.title}
                                    <Show when={answer.field.required}>
                                      <span class="text-destructive ml-1">
                                        *
                                      </span>
                                    </Show>
                                  </span>
                                  <span class="shrink-0 inline-flex items-center gap-1.5 px-2 py-0.5 rounded-md bg-muted text-[10px] font-bold uppercase tracking-wider text-muted-foreground group-hover:bg-accent/10 group-hover:text-accent transition-colors">
                                    <TypeIcon class="w-3 h-3" />
                                    {answer.field.type}
                                  </span>
                                </div>
                                <Show when={answer.field.description}>
                                  <p class="text-xs text-muted-foreground mb-3">
                                    {answer.field.description}
                                  </p>
                                </Show>
                                <div class="mt-1 pt-3 border-t border-border/40 group-hover:border-accent/20 transition-colors">
                                  <Show
                                    when={answer.value}
                                    fallback={
                                      <span class="text-sm text-muted-foreground italic">
                                        No response
                                      </span>
                                    }
                                  >
                                    {(value) => (
                                      <FieldValue
                                        type={answer.field.type}
                                        value={value()}
                                      />
                                    )}
                                  </Show>
                                </div>
                              </div>
                            );
                          }}
                        </For>
                      </div>
                    </div>
                  </Show>
                );
              }}
            </For>
          </div>
        )}
      </Show>
    </Drawer>
  );
}
