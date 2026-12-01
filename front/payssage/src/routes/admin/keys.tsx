import { useMutation, useQueryClient } from "@tanstack/react-query";
import { createFileRoute } from "@tanstack/react-router";
import { useServerFn } from "@tanstack/react-start";
import { useAuth } from "@trieoh/identityx-sdk-ts-react";
import { Check, Copy, Key, Plus } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";
import { createApiKeyServerFn } from "#/features/keys/api";
import { Badge } from "#/shared/ui/shadcn/badge";
import { Button } from "#/shared/ui/shadcn/button";
import { Card, CardContent } from "#/shared/ui/shadcn/card";
import { Input } from "#/shared/ui/shadcn/input";

export const Route = createFileRoute("/admin/keys")({
  component: RouteComponent,
});

function RouteComponent() {
  const queryClient = useQueryClient();
  const { auth } = useAuth();
  const projectId = auth.profile()?.project_id ?? undefined;
  const subjectId = auth.profile()?.id ?? undefined;
  const [name, setName] = useState("");
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const createApiKey = useServerFn(createApiKeyServerFn);

  const createMutation = useMutation({
    mutationFn: async () => {
      if (!projectId || !subjectId) throw new Error("Missing actor context");
      return createApiKey({
        data: {
          projectId,
          subjectId,
          payload: { name },
        },
      });
    },
    onSuccess: (data) => {
      queryClient.invalidateQueries({
        queryKey: ["identityx", projectId, "api_keys"],
      });
      toast.success("API key created");
      setName("");
      navigator.clipboard.writeText(data.raw_key);
      setCopiedId(data.key?.id ?? "new-key");
    },
    onError: (error: Error) => toast.error(error.message),
  });

  const apiKey = createMutation.data?.key;

  return (
    <div className="py-4 px-6 space-y-6">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h1 className="text-lg font-semibold tracking-tight">API Keys</h1>
          <p className="text-sm text-muted-foreground">Your keys</p>
        </div>
      </div>

      <Card>
        <CardContent className="p-6 space-y-4">
          <div className="space-y-2">
            <span className="text-[10px] font-black uppercase tracking-[0.2em]">
              Key name
            </span>
            <Input
              value={name}
              onChange={(event) => setName(event.target.value)}
              placeholder="e.g. Checkout prod key"
              className="rounded-none"
            />
          </div>

          <div className="flex justify-end">
            <Button
              type="button"
              onClick={() => createMutation.mutate()}
              disabled={createMutation.isPending || !name.trim()}
              className="rounded-none gap-2 uppercase tracking-widest font-black"
            >
              <Plus className="size-4" />
              Create Key
            </Button>
          </div>
        </CardContent>
      </Card>

      {apiKey ? (
        <Card>
          <CardContent className="p-6 space-y-4">
            <div className="flex items-center gap-2">
              <Key className="size-4 text-primary" />
              <h2 className="text-sm font-semibold uppercase tracking-[0.2em]">
                New API Key
              </h2>
            </div>
            <div className="rounded-none border border-border bg-muted/40 p-4 font-mono text-sm break-all">
              {createMutation.data?.raw_key}
            </div>
            <div className="flex flex-wrap items-center gap-2 text-xs">
              <Badge variant="outline" className="rounded-none">
                {apiKey.display_prefix}
              </Badge>
              <span className="text-muted-foreground">
                {copiedId === apiKey.id
                  ? "Copied"
                  : "Copy immediately, this value is shown once."}
              </span>
              <Button
                type="button"
                size="sm"
                variant="outline"
                className="rounded-none ml-auto gap-2"
                onClick={() => {
                  const rawKey = createMutation.data?.raw_key ?? null;
                  if (!rawKey) return;
                  navigator.clipboard.writeText(rawKey);
                  setCopiedId(apiKey.id);
                }}
              >
                {copiedId === apiKey.id ? (
                  <Check className="size-4" />
                ) : (
                  <Copy className="size-4" />
                )}
                Copy
              </Button>
            </div>
          </CardContent>
        </Card>
      ) : null}
    </div>
  );
}
