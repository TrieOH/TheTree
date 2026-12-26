import { useQueryClient } from "@trieoh/front-core-solid";
import {
  checkInOccurrence,
  createProgram,
  createProgramOccurrence,
  deleteOccurrence,
  deleteProgram,
  deregisterOccurrence,
  markParticipationAttended,
  patchOccurrence,
  patchProgram,
  registerOccurrence,
} from "@trieoh/univents-api";
import { orvalData } from "@trieoh/api-client";
import type {
  CreateProgramOccurrenceRequest,
  CreateProgramRequest,
  PatchProgramOccurrenceRequest,
  PatchProgramRequest,
  ProgramParticipation,
} from "@trieoh/univents-api/schemas";
import { apiEffect, useEffectMutation } from "@/shared/lib/effect-query";
import { invalidateParticipationCache, syncOccurrence, syncProgram } from "./cache";
import { programKeys } from "./query-keys";
import type {
  OccurrenceCreateOutput,
  OccurrenceI,
  ProgramCreateInput,
  ProgramCreateOutput,
  ProgramI,
} from "../model";

export const registerOccurrenceEffect = (occurrenceId: string) =>
  apiEffect(() =>
    registerOccurrence(occurrenceId).then(orvalData<ProgramParticipation>),
  );

export const deregisterOccurrenceEffect = (occurrenceId: string) =>
  apiEffect(() =>
    deregisterOccurrence(occurrenceId).then(orvalData<ProgramParticipation>),
  );

export const createProgramEffect = (
  editionId: string,
  data: ProgramCreateInput | ProgramCreateOutput,
) =>
  apiEffect(() =>
    createProgram(editionId, data as CreateProgramRequest).then(
      orvalData<ProgramI>,
    ),
  );

export const patchProgramEffect = (
  programId: string,
  data: PatchProgramRequest,
) =>
  apiEffect(() =>
    patchProgram(programId, data).then(
      orvalData<ProgramI>,
    ),
  );

export const deleteProgramEffect = (programId: string) =>
  apiEffect(() => deleteProgram(programId).then(orvalData<ProgramI>));

export const createOccurrenceEffect = (
  programId: string,
  data: OccurrenceCreateOutput,
) =>
  apiEffect(() =>
    createProgramOccurrence(
      programId,
      data as CreateProgramOccurrenceRequest,
    ).then(orvalData<OccurrenceI>),
  );

export const patchOccurrenceEffect = (
  occurrenceId: string,
  data: OccurrenceCreateOutput,
) =>
  apiEffect(() =>
    patchOccurrence(
      occurrenceId,
      data as PatchProgramOccurrenceRequest,
    ).then(orvalData<OccurrenceI>),
  );

export const deleteOccurrenceEffect = (occurrenceId: string) =>
  apiEffect(() => deleteOccurrence(occurrenceId).then(orvalData<OccurrenceI>));

export const markParticipationAttendedEffect = (participationId: string) =>
  apiEffect(() =>
    markParticipationAttended(participationId).then(
      orvalData<ProgramParticipation>,
    ),
  );

export const checkInOccurrenceEffect = (
  occurrenceId: string,
  attendeeId: string,
) =>
  apiEffect(() =>
    checkInOccurrence(occurrenceId, { attendee_id: attendeeId }).then(
      orvalData<ProgramParticipation>,
    ),
  );

type Registration = { editionId: string; occurrenceId: string };

function useRegistrationMutation(action: typeof registerOccurrenceEffect) {
  const client = useQueryClient();
  return useEffectMutation({
    mutationEffect: ({ occurrenceId }: Registration) => action(occurrenceId),
    onSuccess: (_, { editionId }) => invalidateParticipationCache(client, editionId),
  });
}

export const useRegisterOccurrenceMutation = () => useRegistrationMutation(registerOccurrenceEffect);
export const useDeregisterOccurrenceMutation = () => useRegistrationMutation(deregisterOccurrenceEffect);

type ProgramForm = ProgramCreateInput | ProgramCreateOutput;

export function useCreateProgramMutation(editionId: () => string) {
  const client = useQueryClient();
  return useEffectMutation({
    mutationEffect: (data: ProgramForm) => createProgramEffect(editionId(), data),
    onSuccess: (program) => syncProgram(client, program),
  });
}

export function useUpdateProgramMutation() {
  const client = useQueryClient();
  return useEffectMutation({
    retryTransient: true,
    mutationEffect: ({ id, data }: { id: string; data: ProgramForm }) => patchProgramEffect(id, data),
    onSuccess: (program) => syncProgram(client, program),
  });
}

export function useDeleteProgramMutation() {
  const client = useQueryClient();
  return useEffectMutation({
    mutationEffect: deleteProgramEffect,
    onSuccess: (program) => syncProgram(client, program),
  });
}

export function useCreateOccurrenceMutation() {
  const client = useQueryClient();
  return useEffectMutation({
    mutationEffect: ({ programId, data }: { programId: string; data: OccurrenceCreateOutput }) =>
      createOccurrenceEffect(programId, data),
    onSuccess: (occurrence) => syncOccurrence(client, occurrence),
  });
}

export function useUpdateOccurrenceMutation() {
  const client = useQueryClient();
  return useEffectMutation({
    retryTransient: true,
    mutationEffect: ({ id, data }: { id: string; data: OccurrenceCreateOutput }) =>
      patchOccurrenceEffect(id, data),
    onSuccess: (occurrence) => syncOccurrence(client, occurrence),
  });
}

export function useDeleteOccurrenceMutation() {
  const client = useQueryClient();
  return useEffectMutation({
    mutationEffect: deleteOccurrenceEffect,
    onSuccess: (occurrence) => syncOccurrence(client, occurrence),
  });
}

function useAttendanceMutation(action: typeof markParticipationAttendedEffect) {
  const client = useQueryClient();
  return useEffectMutation({
    retryTransient: true,
    mutationEffect: action,
    onSuccess: ({ occurrence_id }) => {
      void client.invalidateQueries({ queryKey: programKeys.participants(occurrence_id) });
    },
  });
}

export const useMarkParticipationAttendedMutation = () =>
  useAttendanceMutation(markParticipationAttendedEffect);

export const useCheckpointCheckInMutation = (occurrenceId: () => string) =>
  useAttendanceMutation((attendeeId) => checkInOccurrenceEffect(occurrenceId(), attendeeId));
