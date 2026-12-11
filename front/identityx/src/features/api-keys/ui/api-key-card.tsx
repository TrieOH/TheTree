import { timeAgo } from "@trieoh/shared-utils";
import { Badge } from "@trieoh/ui-react/shadcn/badge";
import { KeySquare, Trash2 } from "lucide-react";
import type { ActorI } from "@/features/actor/model";
import { cn } from "@/shared/lib/utils";
import type { ApiKeyI } from "../model";

interface ApiKeyCardProps {
  data: ApiKeyI;
  subject?: ActorI;
  onRevoke?: (key: ApiKeyI) => void;
}

function formatKeyPrefix(displayPrefix: string): string {
  const parts = displayPrefix.split("_");
  if (parts.length >= 4) {
    const header = parts.slice(0, 3).join("_");
    const secretPart = parts.slice(3).join("_");
    return `${header}_${secretPart.slice(0, 8)}••••••••`;
  }
  return `${displayPrefix.slice(0, 16)}••••••••`;
}

export function ApiKeyCard({ data, subject, onRevoke }: ApiKeyCardProps) {
  const isRevoked = !!data.revoked_at;
  const isExpired = data.expires_at
    ? new Date(data.expires_at) < new Date()
    : false;

  const status = isRevoked
    ? { label: "Revoked", variant: "destructive" as const }
    : isExpired
      ? { label: "Expired", variant: "outline" as const }
      : { label: "Active", variant: "default" as const };

  const subjectLabel = subject?.email || data.subject_id;
  const subjectType = subject?.type;

  return (
    <div
      className={cn(
        "bg-card rounded-sm w-full cursor-default",
        "ring-1 ring-foreground/10 shadow-xs",
        "flex items-start gap-3 px-4 py-3",
        "hover:ring-foreground/20 duration-150",
        isRevoked && "opacity-60",
      )}
    >
      {/* Icon */}
      <div className="shrink-0 size-9 rounded-full bg-muted ring-1 ring-foreground/10 flex items-center justify-center mt-0.5">
        <KeySquare className="size-4 text-muted-foreground" />
      </div>

      {/* Info */}
      <div className="flex-1 min-w-0">
        <div className="flex items-center gap-2 flex-wrap">
          <span className="text-sm font-semibold truncate">{data.name}</span>
          <Badge variant={status.variant} className="text-[10px] px-1.5 py-0">
            {status.label}
          </Badge>
          {subjectType && (
            <Badge
              variant="secondary"
              className="text-[10px] px-1.5 py-0 capitalize"
            >
              {subjectType}
            </Badge>
          )}
        </div>
        <div className="flex items-center gap-2 mt-0.5">
          <span className="text-xs text-muted-foreground font-mono">
            {formatKeyPrefix(data.display_prefix)}
          </span>
        </div>
        <p className="text-xs text-muted-foreground mt-0.5 truncate">
          Subject:{" "}
          <span className={subject?.email ? "text-foreground/80" : "font-mono"}>
            {subjectLabel}
          </span>
        </p>
        <p className="text-xs text-muted-foreground mt-0.5">
          Created {timeAgo(data.created_at)}
          {data.last_used_at && ` · Last used ${timeAgo(data.last_used_at)}`}
          {data.expires_at && ` · Expires ${timeAgo(data.expires_at)}`}
          {data.revoked_at && ` · Revoked ${timeAgo(data.revoked_at)}`}
        </p>
      </div>

      {/* Revoke button */}
      {!isRevoked && (
        <button
          type="button"
          className={cn(
            "shrink-0 text-muted-foreground p-2 rounded-sm border border-transparent transition-all duration-150 cursor-pointer outline-none self-start mt-0.5",
            "hover:text-destructive hover:bg-destructive/10",
          )}
          onClick={() => onRevoke?.(data)}
          title="Revoke API key"
        >
          <Trash2 className="size-4" />
        </button>
      )}
    </div>
  );
}
