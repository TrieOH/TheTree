import { Button, toast } from "@trieoh/ui-solid";
import { Show, createSignal, onCleanup } from "solid-js";
import Check from "~icons/lucide/check";
import Copy from "~icons/lucide/copy";
import TriangleAlert from "~icons/lucide/triangle-alert";
import { Modal } from "@/widgets/modal/modal";
import type { ApiKeyCreateResponseI } from "../model";

interface ApiKeyCreatedModalProps {
  apiKey: ApiKeyCreateResponseI | null;
  isOpen: boolean;
  onClose: () => void;
}

export function ApiKeyCreatedModal(props: ApiKeyCreatedModalProps) {
  const [copied, setCopied] = createSignal(false);
  let resetTimer: ReturnType<typeof setTimeout> | undefined;
  onCleanup(() => clearTimeout(resetTimer));

  const copyToClipboard = () => {
    const key = props.apiKey?.key;
    if (!key) return;
    void navigator.clipboard.writeText(key);
    setCopied(true);
    toast.success("API Key copied to clipboard");
    clearTimeout(resetTimer);
    resetTimer = setTimeout(() => setCopied(false), 2000);
  };

  return (
    <Show when={props.apiKey}>
      {(apiKey) => (
        <Modal
          isOpen={props.isOpen}
          onClose={props.onClose}
          title="API Key Generated"
          description="Please copy your API key now. You won't be able to see it again."
          footer={
            <div class="flex justify-end pt-1">
              <Button onClick={() => props.onClose()} size="sm" class="font-medium cursor-pointer">
                I've saved the key
              </Button>
            </div>
          }
        >
          <div class="space-y-3">
            {/* Key display */}
            <div class="flex items-center gap-2 bg-muted px-3 py-2.5 rounded-sm ring-1 ring-foreground/10">
              <code class="flex-1 text-xs font-mono text-foreground break-all">{apiKey().key}</code>
              <Button
                size="icon"
                variant="ghost"
                onClick={copyToClipboard}
                aria-label="Copy API key"
                class="shrink-0 size-7 hover:bg-foreground/10 text-muted-foreground hover:text-foreground duration-150 cursor-pointer outline-0"
              >
                <Show when={copied()} fallback={<Copy class="size-3.5" />}>
                  <Check class="size-3.5 text-emerald-500" />
                </Show>
              </Button>
            </div>

            {/* Warning */}
            <div class="flex items-start gap-2.5 px-3 py-2.5 bg-amber-500/10 ring-1 ring-amber-500/20 rounded-sm">
              <TriangleAlert class="size-3.5 text-amber-500 shrink-0 mt-0.5" />
              <p class="text-xs text-amber-700 dark:text-amber-400/80 leading-relaxed">
                Store this key securely. Anyone with access can perform actions on behalf of your
                project.
              </p>
            </div>
          </div>
        </Modal>
      )}
    </Show>
  );
}
