import * as Predicate from "effect/Predicate";
import { StorageImageError } from "@/features/storage/api/index";
import {
  FileSizeExceededError,
  InvalidFileTypeError,
  StorageModerationError,
  StorageUploadNetworkError,
} from "@/features/storage/api";
import type { UploadTaskError } from "../model/types";

export class UploadAssociationError extends Error {
  constructor(
    message: string,
    readonly options: {
      code?: string;
      status?: number;
      retryable?: boolean;
    } = {},
  ) {
    super(message);
    this.name = "UploadAssociationError";
  }

  static from(cause: unknown, fallback = "Não foi possível associar a imagem.") {
    if (cause instanceof UploadAssociationError) return cause;
    const { message, status } = Predicate.isObject(cause) ? cause : {};
    return new UploadAssociationError(
      Predicate.isString(message) && message ? message : fallback,
      { status: Predicate.isNumber(status) && status ? status : 500 },
    );
  }
}

function isStorageConfigurationError(msg?: string): boolean {
  if (!msg) return false;
  const lower = msg.toLowerCase();
  return (
    lower.includes("bucket does not exist") ||
    lower.includes("nosuchbucket") ||
    lower.includes("accessdenied") ||
    lower.includes("invalidaccesskeyid") ||
    lower.includes("signaturedoesnotmatch")
  );
}

export function classifyUploadError(error: unknown): UploadTaskError {
  const occurredAt = Date.now();

  if (error instanceof InvalidFileTypeError || error instanceof FileSizeExceededError) {
    return {
      kind: "validation",
      code: error._tag,
      message: error.message,
      retryable: false,
      requiresReplacement: true,
      occurredAt,
    };
  }

  if (error instanceof StorageModerationError) {
    return {
      kind: "moderation",
      code: error._tag,
      message: error.message,
      retryable: false,
      requiresReplacement: true,
      occurredAt,
    };
  }

  if (error instanceof StorageUploadNetworkError) {
    return {
      kind: "network",
      code: error._tag,
      message: error.message,
      retryable: true,
      requiresReplacement: false,
      occurredAt,
    };
  }

  if (error instanceof StorageImageError) {
    if (error.code === "MODERATION_REJECTED") {
      return {
        kind: "moderation",
        code: error.code,
        message: "A imagem não foi aprovada pela moderação.",
        retryable: false,
        requiresReplacement: true,
        occurredAt,
      };
    }

    if (isStorageConfigurationError(error.message)) {
      return {
        kind: "configuration",
        code: error.code || "STORAGE_CONFIGURATION_ERROR",
        message: error.message || "Erro de configuração no armazenamento.",
        retryable: false,
        requiresReplacement: false,
        occurredAt,
      };
    }

    if (error.status === 400 || error.status === 413 || error.status === 415) {
      return {
        kind: "validation",
        code: error.code,
        message:
          error.message || "O arquivo não atende aos requisitos do upload.",
        retryable: false,
        requiresReplacement: true,
        occurredAt,
      };
    }

    if (error.status === 401 || error.status === 403) {
      return {
        kind: "authentication",
        code: error.code,
        message: "A sessão precisa ser renovada para continuar o upload.",
        retryable: false,
        requiresReplacement: false,
        occurredAt,
      };
    }

    if (
      error.status &&
      error.status < 500 &&
      error.status !== 408 &&
      error.status !== 429
    ) {
      return {
        kind: "unknown",
        code: error.code,
        message: error.message || "O servidor recusou o upload.",
        retryable: false,
        requiresReplacement: false,
        occurredAt,
      };
    }

    return {
      kind: error.status && error.status >= 500 ? "server" : "network",
      code: error.code,
      message: "Não foi possível enviar a imagem.",
      retryable: true,
      requiresReplacement: false,
      occurredAt,
    };
  }

  if (error instanceof UploadAssociationError) {
    const status = error.options.status;
    if (status === 401 || status === 403) {
      return {
        kind: "authentication",
        code: error.options.code ?? "ASSOCIATION_AUTHENTICATION_FAILED",
        message: "A sessão precisa ser renovada para continuar o upload.",
        retryable: false,
        requiresReplacement: false,
        occurredAt,
      };
    }

    if (status === 404) {
      return {
        kind: "not_found",
        code: error.options.code ?? "UPLOAD_OWNER_NOT_FOUND",
        message: "O registro relacionado a esta imagem não existe mais.",
        retryable: false,
        requiresReplacement: false,
        occurredAt,
      };
    }

    return {
      kind: status && status >= 500 ? "server" : "unknown",
      code: error.options.code ?? "ASSOCIATION_FAILED",
      message:
        error.message || "A imagem foi enviada, mas não pôde ser associada.",
      retryable:
        error.options.retryable ??
        (status === undefined ||
          status === 408 ||
          status === 429 ||
          status >= 500),
      requiresReplacement: false,
      occurredAt,
    };
  }

  if (error instanceof TypeError) {
    return {
      kind: "network",
      code: "NETWORK_ERROR",
      message: "Não foi possível conectar ao servidor.",
      retryable: true,
      requiresReplacement: false,
      occurredAt,
    };
  }

  const rawMsg =
    error instanceof Error
      ? error.message
      : typeof error === "string"
        ? error
        : "";
  if (isStorageConfigurationError(rawMsg)) {
    return {
      kind: "configuration",
      code: "STORAGE_CONFIGURATION_ERROR",
      message: rawMsg || "Erro de configuração no armazenamento.",
      retryable: false,
      requiresReplacement: false,
      occurredAt,
    };
  }

  if (Predicate.isObject(error) && Predicate.isNumber(error.code)) {
    const errorId = Predicate.isString(error.error_id) ? error.error_id : undefined;
    const message = Predicate.isString(error.message) ? error.message : undefined;
    if (error.code === 401 || error.code === 403) {
      return {
        kind: "authentication",
        code: errorId ?? "AUTHENTICATION_FAILED",
        message: "A sessão precisa ser renovada para continuar o upload.",
        retryable: false,
        requiresReplacement: false,
        occurredAt,
      };
    }

    if (error.code === 404) {
      return {
        kind: "not_found",
        code: errorId ?? "RECORD_NOT_FOUND",
        message: "O recurso não foi encontrado.",
        retryable: false,
        requiresReplacement: false,
        occurredAt,
      };
    }

    if (error.code === 409) {
      return {
        kind: "conflict",
        code: errorId ?? "CONFLICT",
        message: message || "Conflito de dados.",
        retryable: false,
        requiresReplacement: false,
        occurredAt,
      };
    }

    if (error.code >= 500) {
      return {
        kind: "server",
        code: errorId ?? "SERVER_ERROR",
        message: message || "Ocorreu um erro no servidor.",
        retryable: true,
        requiresReplacement: false,
        occurredAt,
      };
    }
  }

  return {
    kind: "unknown",
    code: "UNEXPECTED_UPLOAD_ERROR",
    message:
      error instanceof Error ? error.message : "Ocorreu um erro inesperado.",
    retryable: true,
    requiresReplacement: false,
    occurredAt,
  };
}
