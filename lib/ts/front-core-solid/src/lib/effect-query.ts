import { useMutation } from "../providers/tanstack-query";
import type { MutationObserverOptions } from "@tanstack/query-core";
import { Data, Effect, Predicate, Schedule } from "effect";

export class MutationNetworkError extends Data.TaggedError(
  "MutationNetworkError",
)<{
  readonly cause: unknown;
  readonly message: string;
}> {}

export class MutationBusinessError extends Data.TaggedError(
  "MutationBusinessError",
)<{
  readonly status: number;
  readonly message: string;
  readonly cause?: unknown;
}> {}

export type ApiMutationError = MutationNetworkError | MutationBusinessError;

// Orval wraps SDK failures in ApiError.envelope. Direct callers expose status.
function failureStatus(error: unknown): number | undefined {
  if (!Predicate.isObject(error)) return;
  const { status, envelope } = error;
  if (Predicate.isNumber(status)) return status;
  if (!Predicate.isObject(envelope)) return;
  return Predicate.isNumber(envelope.code) ? envelope.code : undefined;
}

export function isTransientNetworkError(error: unknown): boolean {
  return isTransient(error, failureStatus(error));
}

function isTransient(error: unknown, status: number | undefined): boolean {
  if (status !== undefined) {
    return status === 429 || (status >= 500 && status < 600);
  }
  return (
    error instanceof TypeError && error.message.toLowerCase().includes("fetch")
  );
}

function toMutationError(cause: unknown): ApiMutationError {
  const status = failureStatus(cause);
  const message = Predicate.hasProperty(cause, "message")
    ? String(cause.message)
    : "Erro inesperado na operação.";

  return isTransient(cause, status)
    ? new MutationNetworkError({ cause, message })
    : new MutationBusinessError({ cause, message, status: status ?? 400 });
}

export const apiEffect = <T>(
  fn: () => Promise<T>,
): Effect.Effect<T, ApiMutationError> =>
  Effect.tryPromise({ try: fn, catch: toMutationError });

export const defaultMutationRetrySchedule = Schedule.exponential(
  "200 millis",
).pipe(Schedule.jittered, Schedule.upTo({ times: 2 }));

export interface ToMutationFnOptions {
  /** Enable only for operations safe to repeat after a lost response. */
  readonly retryTransient?: boolean;
  readonly retrySchedule?: Schedule.Schedule<unknown, unknown>;
}

export const toMutationFn = <TVariables, TData, TError = unknown>(
  effectFn: (variables: TVariables) => Effect.Effect<TData, TError, never>,
  options?: ToMutationFnOptions,
): ((variables: TVariables) => Promise<TData>) => {
  return (variables: TVariables) => {
    const task = effectFn(variables);
    if (!options?.retryTransient) return Effect.runPromise(task);
    return Effect.runPromise(
      Effect.retry(task, {
        schedule: options.retrySchedule ?? defaultMutationRetrySchedule,
        while: (error) => error instanceof MutationNetworkError,
      }),
    );
  };
};

export interface UseEffectMutationOptions<TData, TError, TVariables>
  extends
    ToMutationFnOptions,
    Omit<
      MutationObserverOptions<TData, TError, TVariables>,
      "mutationKey" | "mutationFn" | "retry" | "retryDelay"
    > {
  readonly mutationEffect: (
    variables: TVariables,
  ) => Effect.Effect<TData, TError, never>;
}

export function useEffectMutation<TData, TError = Error, TVariables = void>(
  options: UseEffectMutationOptions<TData, TError, TVariables>,
) {
  const { mutationEffect, retryTransient, retrySchedule, ...rest } = options;
  return useMutation<TData, TError, TVariables>({
    ...rest,
    retry: false,
    mutationFn: toMutationFn(mutationEffect, { retryTransient, retrySchedule }),
  });
}
