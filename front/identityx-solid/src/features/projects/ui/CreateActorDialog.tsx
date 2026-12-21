import type { ActorType } from "@trieoh/identityx-api/schemas";
import { Button, Dialog, InputLabel, toast } from "@trieoh/ui-solid";
import { createSignal } from "solid-js";
import { accessInput, AccessSelect } from "@/features/admin/shell/AccessFields";
import { httpMessage } from "@/features/admin/shell/errors";
import { value } from "@/features/admin/shell/Settings";
import { createProjectActor } from "../api/mutations";

const actorTypes = [
  { value: "human", label: "Human · Password" },
  { value: "service", label: "Service · API key" },
  { value: "machine", label: "Machine · API key" },
];

export function CreateActorDialog(props: { projectId: string; close: () => void }) {
  const [type, setType] = createSignal<ActorType>("service");
  const [saving, setSaving] = createSignal(false);
  const isHuman = () => type() === "human";

  async function submit(form: HTMLFormElement) {
    if (saving()) return;
    const email = value(new FormData(form), "email");
    if (isHuman() && !email) return toast.error("Enter an email address.");

    setSaving(true);
    try {
      await createProjectActor(props.projectId, {
        type: type(),
        auth_method: isHuman() ? "password" : "api_key",
        email: email || undefined,
      });
      toast.success("Actor created.");
      props.close();
    } catch (error) {
      toast.error(httpMessage(error) ?? "Could not create this actor. Check the details and try again.");
    } finally {
      setSaving(false);
    }
  }

  return (
    <Dialog
      open
      class="font-body sm:max-w-115"
      title="New actor"
      preventClose={saving()}
      onOpenChange={(open) => {
        if (!open && !saving()) props.close();
      }}
    >
      <form class="space-y-4 text-sm" onSubmit={(event) => {
        event.preventDefault();
        void submit(event.currentTarget);
      }}>
        <AccessSelect
          caption="Actor type"
          placeholder="Actor type"
          aria-label="Actor type"
          searchable={false}
          value={type()}
          options={actorTypes}
          onChange={(value) => {
            if (value === "human" || value === "service" || value === "machine") setType(value);
          }}
        />
        <InputLabel
          {...accessInput}
          name="email"
          label={isHuman() ? "Email address" : "Email address (optional)"}
          type="email"
          required={isHuman()}
        />
        <div class="flex justify-end gap-2">
          <Button type="button" variant="ghost" disabled={saving()} onClick={props.close}>Cancel</Button>
          <Button type="submit" disabled={saving()}>{saving() ? "Creating…" : "Create actor"}</Button>
        </div>
      </form>
    </Dialog>
  );
}
