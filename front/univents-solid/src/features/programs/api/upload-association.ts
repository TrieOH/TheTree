import { Effect } from "effect";
import {
  UploadAssociationError,
  registerUploadAssociationHandler,
} from "@/features/upload-queue";
import { appQueryClient } from "@/shared/lib/query-client";
import { patchProgramEffect } from "./mutations";
import { syncProgram } from "./cache";

async function associateProgramImage(
  task: {
    owner: { id: string };
    association?: { input?: Record<string, unknown> };
  },
  uploadedUrl: string,
) {
  const editionId = task.association?.input?.editionId;
  if (typeof editionId !== "string") {
    throw new UploadAssociationError("Edição da programação não encontrada.", {
      status: 400,
    });
  }

  try {
    const program = await Effect.runPromise(
      patchProgramEffect(task.owner.id, { banner_url: uploadedUrl }),
    );
    await syncProgram(appQueryClient, program);
  } catch (err: unknown) {
    throw UploadAssociationError.from(err, "Não foi possível associar a imagem à programação.");
  }
}

registerUploadAssociationHandler("program-image", associateProgramImage);
