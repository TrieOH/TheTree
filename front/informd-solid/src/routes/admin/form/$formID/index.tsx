import { createFileRoute } from "@tanstack/solid-router";
import { useMutation, useQuery, useQueryClient } from "@trieoh/front-core-solid";
import { toast } from "@trieoh/ui-solid";
import { createMemo, createSignal, Show } from "solid-js";
import {
  allSelectConfigsQueryOptions,
  allStepsFieldsQueryOptions,
  bulkEditFieldsFn,
  createFieldFn,
  deleteFieldFn,
  editFieldSelectConfigFn,
} from "@/features/fields/api";
import { useStepsFields } from "@/features/fields/api/use-steps-fields";
import type {
  CreateFieldRequestI,
  CreateFieldSelectConfigRequestI,
  FieldI,
  FieldUpdateI,
} from "@/features/fields/model";
import { createFieldRequestSchema, fieldUpdateRequestSchema } from "@/features/fields/model";
import { getFieldFormDefs } from "@/features/fields/model/field-defs";
import { deriveFieldKey } from "@/features/fields/ui/field-auto-key";
import {
  allUserArchivedFormsQueryOptions,
  allUserFormsQueryOptions,
  formResponseCountQueryOptions,
} from "@/features/forms/api";
import type { FormI } from "@/features/forms/model";
import FormAdminHeader from "@/features/forms/ui/form-admin-header";
import {
  allNamespacesArchivedFormsQueryOptions,
  allNamespacesFormsQueryOptions,
} from "@/features/namespaces/api";
import { allFormsStepsQueryOptions, bulkEditStepsFn, createStepFn } from "@/features/steps/api";
import type { StepCreateI, StepI, StepUpdateI } from "@/features/steps/model";
import { stepCreateSchema, stepUpdateSchema } from "@/features/steps/model";
import { StepCarousel } from "@/features/steps/ui/step-carousel";
import { useLayoutHeader } from "@/shared/lib/hooks/layout-context";
import { appQueryClient, errorMessage } from "@/shared/lib/query-client";
import { warmQuery } from "@/shared/lib/route-data";
import type { FieldDefinition } from "@/shared/model/form-types";
import FormModal from "@/widgets/modal/form-modal";
import { ConfirmModal } from "@/widgets/modal/modal";

export const Route = createFileRoute("/admin/form/$formID/")({
  loader: ({ params }) => warmQuery(appQueryClient, allFormsStepsQueryOptions(params.formID)),
  component: RouteComponent,
});

/** Textarea "a\nb\n" -> ["a", "b"]; arrays pass through. */
type SelectOption = { label: string; value: string };

/**
 * Textarea lines -> `{ label, value }` options. The API stores options as
 * objects (bare strings are rejected with 400); the React editor sent strings.
 */
function parseOptions(raw: unknown): SelectOption[] {
  const lines =
    typeof raw === "string"
      ? raw.split("\n")
      : Array.isArray(raw)
        ? raw.map(optionLabel)
        : [];
  return lines
    .map((line) => line.trim())
    .filter(Boolean)
    .map((label) => ({ label, value: label }));
}

/** Reads either shape: legacy strings or `{ label, value }` objects. */
function optionLabel(option: unknown): string {
  if (option && typeof option === "object") {
    const { label, value } = option as { label?: unknown; value?: unknown };
    return String(label ?? value ?? "");
  }
  return String(option ?? "");
}

const ADD_STEP_FIELDS: FieldDefinition<StepCreateI>[] = [
  { name: "title", label: "Step Title", type: "text", placeholder: "e.g. Personal Information" },
  {
    name: "position_hint",
    label: "Position (System Managed)",
    type: "number",
    disabled: true,
    placeholder: "Position is automatically assigned",
  },
  {
    name: "description",
    label: "Step Description",
    type: "textarea",
    rows: 4,
    placeholder: "e.g. Collect basic personal information from the user",
  },
];

const EDIT_STEP_FIELDS: FieldDefinition<StepUpdateI>[] = [
  { name: "title", label: "Step Title", type: "text", placeholder: "e.g. Personal Information" },
  {
    name: "description",
    label: "Step Description",
    type: "textarea",
    rows: 4,
    placeholder: "e.g. Collect basic personal information from the user.",
  },
];

const ADD_FIELD_FIELDS = getFieldFormDefs<CreateFieldRequestI>({
  name: "position_hint",
  label: "Position (auto)",
  type: "number",
  disabled: true,
});

const EDIT_FIELD_FIELDS = getFieldFormDefs<FieldUpdateI>();

function RouteComponent() {
  const queryClient = useQueryClient();
  const params = Route.useParams();
  const search = Route.useSearch();
  const formID = () => params().formID;
  const namespaceID = () => search().namespaceID;

  const stepsQuery = useQuery(() => allFormsStepsQueryOptions(formID()));
  const steps = () => stepsQuery().data ?? [];
  const stepsKey = () => allFormsStepsQueryOptions(formID()).queryKey;

  // The form itself comes from the (personal or namespace) form lists.
  const formsQueryOptions = () => {
    const ns = namespaceID();
    return ns ? allNamespacesFormsQueryOptions(ns) : allUserFormsQueryOptions();
  };
  const archivedFormsQueryOptions = () => {
    const ns = namespaceID();
    return ns ? allNamespacesArchivedFormsQueryOptions(ns) : allUserArchivedFormsQueryOptions();
  };
  const formsQuery = useQuery<FormI[]>(formsQueryOptions);
  const archivedFormsQuery = useQuery<FormI[]>(archivedFormsQueryOptions);

  const form = createMemo(() =>
    [...(formsQuery().data ?? []), ...(archivedFormsQuery().data ?? [])].find(
      (f) => f.id === formID(),
    ),
  );

  const countQuery = useQuery(() => formResponseCountQueryOptions(formID()));
  const responseCount = () => countQuery().data?.count ?? 0;

  const updateFormData = (updatedForm: FormI) => {
    const replace = (oldData: FormI[] = []) =>
      oldData.map((f) => (f.id === formID() ? updatedForm : f));
    queryClient.setQueryData(formsQueryOptions().queryKey, replace);
    queryClient.setQueryData(archivedFormsQueryOptions().queryKey, replace);
  };

  const [isCreateOpen, setIsCreateOpen] = createSignal(false);
  const [isEditOpen, setIsEditOpen] = createSignal(false);
  const [editingStep, setEditingStep] = createSignal<StepI | null>(null);
  const [defaultValues, setDefaultValues] = createSignal<Partial<StepCreateI>>({});
  const [addContext, setAddContext] = createSignal<string | null>(null);
  const [focusedStepId, setFocusedStepId] = createSignal<string | null>(null);
  const [focusKey, setFocusKey] = createSignal(0);

  const [isFieldCreateOpen, setIsFieldCreateOpen] = createSignal(false);
  const [isFieldEditOpen, setIsFieldEditOpen] = createSignal(false);
  const [isFieldDeleteOpen, setIsFieldDeleteOpen] = createSignal(false);
  const [fieldStepContext, setFieldStepContext] = createSignal<StepI | null>(null);
  const [fieldCreateDefaults, setFieldCreateDefaults] = createSignal<Partial<CreateFieldRequestI>>({});
  const [editingField, setEditingField] = createSignal<FieldI | null>(null);
  const [deletingField, setDeletingField] = createSignal<FieldI | null>(null);

  // Fetch select_config when editing a "select" field
  const selectConfigQuery = useQuery(() => {
    const field = editingField();
    return {
      ...allSelectConfigsQueryOptions(field?.id ?? "", formID(), field?.step_id ?? ""),
      enabled: !!field && field.type === "select",
    };
  });

  // Merge editingField + fetched select_config into edit modal defaults
  const editFieldDefaults = createMemo(() => {
    const field = editingField();
    if (!field) return undefined;
    const config = selectConfigQuery().data;
    if (field.type !== "select" || !config) return field;
    return {
      ...field,
      select_config: {
        behaviour: config.behaviour,
        value_type: config.value_type,
        options: Array.isArray(config.options) ? config.options.map(optionLabel).join("\n") : "",
      },
    };
  });

  const count = () => steps().length;
  const maxPosition = () =>
    count() === 0 ? 0 : Math.max(...steps().map((s) => s.position_hint));

  // Fetch fields for ALL steps so any step the carousel shows has its fields ready
  const fieldsByStepId = useStepsFields(formID, () => steps().map((s) => s.id));

  const openAddModal = (requestedHint: number, contextName?: string) => {
    // Check if hint is already taken
    const isTaken = steps().some((s) => s.position_hint === requestedHint);
    const finalHint = isTaken ? maxPosition() + 1 : requestedHint;

    setDefaultValues({ position_hint: finalHint });
    setAddContext(contextName || null);
    setIsCreateOpen(true);
  };

  const openEditModal = (step: StepI) => {
    setEditingStep(step);
    setIsEditOpen(true);
  };

  useLayoutHeader(() => (
    <Show when={form()}>
      {(current) => (
        <FormAdminHeader
          title="Steps"
          description={
            count() === 0
              ? "No steps yet in this form"
              : `${count()} step${count() !== 1 ? "s" : ""} in this form`
          }
          form={current()}
          namespaceID={namespaceID()}
          responseCount={responseCount()}
          onUpdate={updateFormData}
        />
      )}
    </Show>
  ));

  const addStepMutation = useMutation<StepI, unknown, StepCreateI>({
    mutationFn: (data) => createStepFn(data, formID()),
    onSuccess: (step) => {
      queryClient.setQueryData(stepsKey(), (oldData: StepI[] = []) =>
        [...oldData, step].sort((a, b) => a.position_hint - b.position_hint),
      );
      setIsCreateOpen(false);
      toast.success("Step added successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to add step")),
  });

  const editStepMutation = useMutation<void, unknown, StepUpdateI>({
    mutationFn: (data) => bulkEditStepsFn([data], formID()),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: stepsKey() });
      setIsEditOpen(false);
      setEditingStep(null);
      toast.success("Step updated successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to update step")),
  });

  type MoveVars = { stepId: string; direction: "left" | "right" };

  const moveStepMutation = useMutation<void, unknown, MoveVars>({
    mutationFn: ({ stepId, direction }) => {
      const currentStep = steps().find((s) => s.id === stepId);
      if (!currentStep) throw new Error("Step not found");

      const neighborPosition =
        direction === "left" ? currentStep.position_hint - 1 : currentStep.position_hint + 1;
      const neighborStep = steps().find((s) => s.position_hint === neighborPosition);
      if (!neighborStep) throw new Error("No adjacent step found");

      return bulkEditStepsFn(
        [
          {
            id: currentStep.id,
            title: currentStep.title,
            description: currentStep.description,
            position_hint: neighborStep.position_hint,
          },
          {
            id: neighborStep.id,
            title: neighborStep.title,
            description: neighborStep.description,
            position_hint: currentStep.position_hint,
          },
        ],
        formID(),
      );
    },
    onSuccess: (_, variables) => {
      queryClient.setQueryData(stepsKey(), (oldData: StepI[] = []) => {
        const currentStep = oldData.find((s) => s.id === variables.stepId);
        if (!currentStep) return oldData;

        const neighborPosition =
          variables.direction === "left"
            ? currentStep.position_hint - 1
            : currentStep.position_hint + 1;

        return oldData
          .map((s) => {
            if (s.id === variables.stepId) return { ...s, position_hint: neighborPosition };
            if (s.position_hint === neighborPosition) {
              return { ...s, position_hint: currentStep.position_hint };
            }
            return s;
          })
          .sort((a, b) => a.position_hint - b.position_hint);
      });
      setFocusedStepId(variables.stepId);
      setFocusKey((k) => k + 1);
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to reorder step")),
  });

  type FieldCreateVars = { data: CreateFieldRequestI; step: StepI };

  const addFieldMutation = useMutation<FieldI, unknown, FieldCreateVars>({
    mutationFn: ({ data, step }) => createFieldFn(data, formID(), step.id),
    onSuccess: (_, { step }) => {
      void queryClient.invalidateQueries({
        queryKey: allStepsFieldsQueryOptions(formID(), step.id).queryKey,
      });
      setIsFieldCreateOpen(false);
      setFieldStepContext(null);
      toast.success("Field added successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to add field")),
  });

  type FieldEditVars = { data: FieldUpdateI; step: StepI };

  const editFieldMutation = useMutation<void, unknown, FieldEditVars>({
    mutationFn: ({ data, step }) => {
      // Separate select_config - it goes through its own endpoint
      const { select_config: _, ...fieldData } = data;
      return bulkEditFieldsFn([fieldData], formID(), step.id);
    },
    onSuccess: (_, { step }) => {
      void queryClient.invalidateQueries({
        queryKey: allStepsFieldsQueryOptions(formID(), step.id).queryKey,
      });
      setIsFieldEditOpen(false);
      setEditingField(null);
      toast.success("Field updated successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to update field")),
  });

  type SelectConfigVars = {
    config: CreateFieldSelectConfigRequestI;
    fieldId: string;
    stepId: string;
  };

  const editFieldSelectConfigMutation = useMutation<unknown, unknown, SelectConfigVars>({
    mutationFn: ({ config, fieldId, stepId }) =>
      editFieldSelectConfigFn(config, fieldId, formID(), stepId),
    onSuccess: (_, { fieldId, stepId }) => {
      void queryClient.invalidateQueries({
        queryKey: allSelectConfigsQueryOptions(fieldId, formID(), stepId).queryKey,
      });
      toast.success("Select config updated");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to update select config")),
  });

  type FieldDeleteVars = { fieldId: string; stepId: string };

  const deleteFieldMutation = useMutation<void, unknown, FieldDeleteVars>({
    mutationFn: ({ fieldId, stepId }) => deleteFieldFn(fieldId, formID(), stepId),
    onSuccess: (_, { stepId }) => {
      void queryClient.invalidateQueries({
        queryKey: allStepsFieldsQueryOptions(formID(), stepId).queryKey,
      });
      setIsFieldDeleteOpen(false);
      setDeletingField(null);
      toast.success("Field deleted successfully");
    },
    onError: (error) => toast.error(errorMessage(error, "Failed to delete field")),
  });

  // Errors are reported by each mutation's onError.
  const ignore = () => undefined;

  const openAddFieldModal = (step: StepI) => {
    setFieldStepContext(step);
    setFieldCreateDefaults({
      title: "",
      key: "",
      position_hint: (fieldsByStepId()[step.id]?.length ?? 0) + 1,
      required: false,
    });
    setIsFieldCreateOpen(true);
  };

  const openEditFieldModal = (field: FieldI) => {
    setEditingField(field);
    setIsFieldEditOpen(true);
  };

  const openDeleteFieldModal = (field: FieldI) => {
    setDeletingField(field);
    setIsFieldDeleteOpen(true);
  };

  const handleAddFieldSubmit = (data: CreateFieldRequestI) => {
    const step = fieldStepContext();
    if (!step) return;

    // Transform select_config.options from textarea string -> array of strings
    const payload: CreateFieldRequestI =
      typeof data.select_config?.options === "string"
        ? {
            ...data,
            select_config: { ...data.select_config, options: parseOptions(data.select_config.options) },
          }
        : data;

    addFieldMutation.mutateAsync({ data: payload, step }).catch(ignore);
  };

  const handleEditFieldSubmit = (data: FieldUpdateI) => {
    const field = editingField();
    if (!field) return;
    // Find the step that owns this field
    const step = steps().find((s) => s.id === field.step_id);
    if (!step) return;

    // 1. Update the field itself (without select_config)
    editFieldMutation.mutateAsync({ data, step }).catch(ignore);

    // 2. If type is "select" and select_config was provided, update it separately
    if (data.type === "select" && data.select_config) {
      editFieldSelectConfigMutation
        .mutateAsync({
          config: {
            behaviour: data.select_config.behaviour,
            value_type: data.select_config.value_type,
            options: parseOptions(data.select_config.options),
          },
          fieldId: field.id,
          stepId: field.step_id,
        })
        .catch(ignore);
    }
  };

  const handleDeleteFieldConfirm = () => {
    const field = deletingField();
    if (!field) return;
    deleteFieldMutation.mutateAsync({ fieldId: field.id, stepId: field.step_id }).catch(ignore);
  };

  /**
   * Persists a new field order (drag and drop or keyboard) with one bulk edit.
   * The cache is updated first so the list doesn't snap back while saving.
   */
  const handleReorderFields = (step: StepI, fieldIds: string[]) => {
    const stepFields = fieldsByStepId()[step.id] ?? [];
    if (stepFields.length === 0) return;

    const fieldMap = new Map(stepFields.map((f) => [f.id, f]));
    const reordered = fieldIds.flatMap((id, idx) => {
      const field = fieldMap.get(id);
      return field ? [{ ...field, position_hint: idx + 1 }] : [];
    });
    if (reordered.length !== stepFields.length) return;

    // The bulk edit replaces every column, so send the whole field (the React
    // version sent only key/title/position/required/type, which cleared the
    // description, placeholder, default value and config on reorder).
    const updatedFields: FieldUpdateI[] = reordered.map((field) => ({
      id: field.id,
      key: field.key,
      title: field.title,
      description: field.description,
      position_hint: field.position_hint,
      required: field.required,
      type: field.type,
      placeholder: field.placeholder,
      default_value: field.default_value,
      config: field.config,
    }));

    const fieldsKey = allStepsFieldsQueryOptions(formID(), step.id).queryKey;
    queryClient.setQueryData(fieldsKey, reordered);

    bulkEditFieldsFn(updatedFields, formID(), step.id)
      .catch((error: unknown) => toast.error(errorMessage(error, "Failed to reorder fields")))
      .finally(() => void queryClient.invalidateQueries({ queryKey: fieldsKey }));
  };

  return (
    <div>
      <StepCarousel
        steps={steps()}
        focusedStepId={focusedStepId()}
        focusKey={focusKey()}
        fieldsByStepId={fieldsByStepId()}
        onMoveStep={(stepId, direction) =>
          moveStepMutation.mutateAsync({ stepId, direction }).catch(ignore)
        }
        onEditStep={openEditModal}
        onAddAfter={(hint) =>
          openAddModal(
            hint,
            `after "${steps().find((s) => s.position_hint === hint - 1)?.title || "step"}"`,
          )
        }
        onAddField={openAddFieldModal}
        onEditField={openEditFieldModal}
        onDeleteField={openDeleteFieldModal}
        onReorderFields={handleReorderFields}
      />

      <FormModal<StepCreateI>
        title="Add Step"
        description={
          addContext()
            ? `This step will be created ${addContext()}.`
            : "Create a new step for this form."
        }
        buttonTitle="Add Step"
        schema={stepCreateSchema}
        formId="add-step-form"
        isOpen={isCreateOpen()}
        defaultValues={defaultValues()}
        onClose={() => setIsCreateOpen(false)}
        onSubmit={(data) => addStepMutation.mutateAsync(data).catch(ignore)}
        fields={ADD_STEP_FIELDS}
        disabled={addStepMutation.result().isPending}
      />

      <FormModal<StepUpdateI>
        title="Edit Step"
        description="Update the step's information."
        buttonTitle="Save Changes"
        schema={stepUpdateSchema}
        formId="edit-step-form"
        isOpen={isEditOpen()}
        defaultValues={editingStep() ?? undefined}
        onClose={() => setIsEditOpen(false)}
        onSubmit={(data) => editStepMutation.mutateAsync(data).catch(ignore)}
        fields={EDIT_STEP_FIELDS}
        disabled={editStepMutation.result().isPending}
      />

      {/* Field: Create */}
      <FormModal<CreateFieldRequestI>
        title="Add Field"
        description={
          fieldStepContext()
            ? `Add a new field to "${fieldStepContext()?.title}".`
            : "Add a new field to this step."
        }
        buttonTitle="Add Field"
        schema={createFieldRequestSchema}
        formId="add-field-form"
        isOpen={isFieldCreateOpen()}
        defaultValues={fieldCreateDefaults()}
        onClose={() => {
          setIsFieldCreateOpen(false);
          setFieldStepContext(null);
        }}
        onSubmit={handleAddFieldSubmit}
        fields={ADD_FIELD_FIELDS}
        disabled={addFieldMutation.result().isPending}
        onFieldChange={deriveFieldKey}
      />

      {/* Field: Edit */}
      <FormModal<FieldUpdateI>
        title="Edit Field"
        description={
          editingField() ? `Update "${editingField()?.title}".` : "Update the field."
        }
        buttonTitle="Save Changes"
        schema={fieldUpdateRequestSchema}
        formId="edit-field-form"
        isOpen={isFieldEditOpen()}
        defaultValues={editFieldDefaults()}
        onClose={() => {
          setIsFieldEditOpen(false);
          setEditingField(null);
        }}
        onSubmit={handleEditFieldSubmit}
        fields={EDIT_FIELD_FIELDS}
        disabled={
          editFieldMutation.result().isPending || editFieldSelectConfigMutation.result().isPending
        }
        onFieldChange={deriveFieldKey}
      />

      {/* Field: Delete confirmation */}
      <ConfirmModal
        isOpen={isFieldDeleteOpen()}
        onClose={() => {
          setIsFieldDeleteOpen(false);
          setDeletingField(null);
        }}
        onConfirm={handleDeleteFieldConfirm}
        title="Delete Field"
        description={
          deletingField()
            ? `Are you sure you want to delete "${deletingField()?.title}"? This action cannot be undone.`
            : "Are you sure you want to delete this field?"
        }
        confirmText="Delete"
        variant="destructive"
        isLoading={deleteFieldMutation.result().isPending}
      />
    </div>
  );
}
