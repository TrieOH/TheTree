import type { JSX } from "@solidjs/web";
import { AlertModal, Dialog } from "@trieoh/ui-solid";

export interface ModalProps {
  isOpen: boolean;
  onClose: () => void;
  title: string;
  description?: string;
  children?: JSX.Element;
  footer?: JSX.Element;
  /** Keeps the modal open (Escape and backdrop are ignored), e.g. while saving. */
  preventClose?: boolean;
}

/** The app's base dialog: title, optional description, body and footer. */
export function Modal(props: ModalProps) {
  return (
    <Dialog
      open={props.isOpen}
      onOpenChange={(open) => {
        if (!open) props.onClose();
      }}
      preventClose={props.preventClose}
      size="sm"
      class="rounded-sm border-border sm:max-w-106.25"
      title={props.title}
      description={props.description}
      footer={props.footer}
    >
      <div class="py-4 px-2">{props.children}</div>
    </Dialog>
  );
}

export interface ConfirmModalProps {
  isOpen: boolean;
  onClose: () => void;
  onConfirm: () => void | Promise<void>;
  title: string;
  description: string;
  confirmText?: string;
  variant?: "default" | "destructive";
  isLoading?: boolean;
}

/** Yes/no confirmation (archive, delete, remove member, ...). */
export function ConfirmModal(props: ConfirmModalProps) {
  return (
    <AlertModal
      open={props.isOpen}
      onOpenChange={(open) => {
        if (!open) props.onClose();
      }}
      title={props.title}
      description={props.description}
      variant={props.variant ?? "default"}
      cancelLabel="Cancel"
      confirmLabel={props.isLoading ? "Processing..." : (props.confirmText ?? "Confirm")}
      loading={props.isLoading}
      onConfirm={props.onConfirm}
    />
  );
}
