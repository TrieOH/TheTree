import { useQuery } from "@trieoh/front-core-solid";
import { For, Match, Show, Switch } from "solid-js";
import AlertCircle from "~icons/lucide/circle-alert";
import Check from "~icons/lucide/check";
import { errorMessage } from "@/shared/lib/query-client";
import { allFormsAnswerableQueryOptions } from "../../api";
import { useAnswerForm } from "../../hooks/use-answer-form";
import type { FormAnswerableI } from "../../model";
import { FieldRenderer } from "./field-renderer";
import { FormFooter } from "./form-footer";
import ProgressBar from "./progress-bar";
import { ReviewStep } from "./review-step";

export interface FormContainerProps {
  formId: string;
}

export default function FormContainer(props: FormContainerProps) {
  const query = useQuery(() => ({
    ...allFormsAnswerableQueryOptions(props.formId),
    // A refetch mid-fill must not swap the form (or an error) under the respondent.
    refetchOnWindowFocus: false,
    refetchOnReconnect: false,
  }));

  return (
    <Switch fallback={<LoadingForm />}>
      <Match when={query().data}>
        {(form) => (
          // Keyed on the form id: a different form starts from a clean state.
          <Show when={props.formId} keyed>
            {(formId) => <FormContent formId={formId} form={form()} />}
          </Show>
        )}
      </Match>
      <Match when={query().isError}>
        <div class="flex min-h-[40vh] w-full max-w-xl flex-col items-center justify-center gap-4 rounded-lg border border-destructive/20 bg-destructive/5 p-8 text-center shadow-sm">
          <div class="flex h-12 w-12 items-center justify-center rounded-full bg-destructive/10 text-destructive">
            <AlertCircle class="size-6" />
          </div>
          <div>
            <h2 class="text-lg font-bold text-foreground">Form not found</h2>
            <p class="mt-1 text-sm text-muted-foreground">
              {errorMessage(query().error, "This form is not available.")}
            </p>
          </div>
          <button
            type="button"
            onClick={() => window.location.reload()}
            class="mt-2 text-sm font-semibold text-primary hover:underline"
          >
            Try again
          </button>
        </div>
      </Match>
    </Switch>
  );
}

function LoadingForm() {
  return (
    <div class="flex min-h-[60vh] flex-col items-center justify-center gap-4">
      <div class="h-10 w-10 animate-spin rounded-full border-3 border-muted border-t-primary" />
      <p class="text-sm text-muted-foreground">Loading form...</p>
    </div>
  );
}

function FormContent(props: { formId: string; form: FormAnswerableI }) {
  const state = useAnswerForm(
    () => props.formId,
    () => props.form,
  );

  const currentStep = () => state.steps()[state.currentStepIndex()];
  const stepFields = () =>
    state.isReviewStep()
      ? []
      : [...state.fields()[currentStep().step.id]].sort(
          (a, b) => a.field.position_hint - b.field.position_hint,
        );
  const isLastStep = () => state.currentStepIndex() === state.totalStepsCount() - 1;

  return (
    <Switch>
      <Match when={state.submitted()}>
        <div class="flex min-h-[60vh] flex-col items-center justify-center gap-4">
          <div class="flex h-16 w-16 items-center justify-center rounded-full bg-green-500 text-white">
            <Check class="size-8" />
          </div>
          <h2 class="text-xl font-bold text-foreground">Form submitted!</h2>
          <p class="text-sm text-muted-foreground">
            Your responses have been recorded successfully.
          </p>
        </div>
      </Match>

      <Match when={state.steps().length === 0}>
        <div class="flex min-h-[40vh] w-full max-w-xl flex-col items-center justify-center gap-4 rounded-lg border border-border bg-card p-8 text-center shadow-sm">
          <div class="flex h-12 w-12 items-center justify-center rounded-full bg-muted text-muted-foreground">
            <AlertCircle class="size-6" />
          </div>
          <div>
            <h2 class="text-lg font-bold text-foreground">Empty Form</h2>
            <p class="mt-1 text-sm text-muted-foreground">
              This form doesn't have any steps or fields to display yet.
            </p>
          </div>
        </div>
      </Match>

      <Match when={true}>
        <div class="w-full max-w-xl overflow-hidden rounded-lg border border-border bg-card shadow-sm">
          <div class="h-2 w-full bg-primary" />
          <ProgressBar
            currentStep={state.currentStepIndex()}
            totalSteps={state.totalStepsCount()}
          />

          <div class="px-6 pb-6 pt-6">
            <h1 class="mb-1 text-xl font-bold text-foreground sm:text-lg">
              {state.isReviewStep() ? "Review & Submit" : currentStep().step.title}
            </h1>
            <Show when={state.isReviewStep() || currentStep().step.description}>
              <p class="mb-6 text-sm leading-relaxed text-muted-foreground">
                {state.isReviewStep()
                  ? "Please review your information before final submission."
                  : currentStep().step.description}
              </p>
            </Show>

            <Show
              when={!state.isReviewStep()}
              fallback={
                <ReviewStep
                  steps={state.steps()}
                  fields={state.fields()}
                  formData={state.formData()}
                />
              }
            >
              <div class="space-y-1">
                <For each={stepFields()}>
                  {(field) => (
                    <FieldRenderer
                      field={field}
                      value={state.formData()[field.field.id]}
                      error={state.errors()[field.field.id]}
                      onChange={state.setFieldValue}
                    />
                  )}
                </For>
              </div>
            </Show>
          </div>

          <FormFooter
            showBack={state.currentStepIndex() > 0}
            isLastStep={isLastStep()}
            submitting={state.submitting()}
            onBack={state.goBack}
            onNext={() => (isLastStep() ? void state.submit() : state.goNext())}
          />
        </div>
      </Match>
    </Switch>
  );
}
