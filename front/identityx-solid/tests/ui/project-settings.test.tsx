import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import { ProjectSettingsPage } from "@/features/projects/ui/ProjectSettingsPage";

const mounted = vi.hoisted(() => vi.fn());
vi.mock("@trieoh/identityx-sdk-ts-solid", () => ({
  useAuth: () => ({ auth: { profile: () => ({ id: "owner" }) } }),
}));
vi.mock("@trieoh/front-core-solid", async (original) => ({
  ...(await original<typeof import("@trieoh/front-core-solid")>()),
  useQuery: (options: () => { queryKey: unknown[] }) => () => ({
    data: options().queryKey[2] === "getProjectVerification"
      ? { verified: false, requirements: [{ met: true }, { met: false }] }
      : { id: "p", owner_id: "owner" },
  }),
}));
vi.mock("@/features/projects/ui/ProjectGeneralSettings", () => ({
  ProjectGeneralSettings: () => <input aria-label="Draft" />,
}));
vi.mock("@/features/projects/ui/ProjectVerificationSection", () => ({
  ProjectVerificationSection: () => {
    mounted();
    return <div>Checklist</div>;
  },
}));

afterEach(() => {
  cleanup();
  mounted.mockClear();
});

it("mounts the verification form on demand and preserves form state across tabs", async () => {
  render(() => <ProjectSettingsPage projectId="p" />);
  expect(mounted).not.toHaveBeenCalled();
  expect(screen.getByText("1/2")).toBeTruthy();
  const draft = screen.getByLabelText<HTMLInputElement>("Draft");
  draft.value = "Not saved";
  await fireEvent.click(screen.getByText("Verification"));
  expect(screen.getByText("Checklist")).toBeTruthy();
  await fireEvent.click(screen.getByText("General"));
  expect(screen.getByLabelText<HTMLInputElement>("Draft").value).toBe("Not saved");
  await fireEvent.click(screen.getByText("Verification"));
  expect(mounted).toHaveBeenCalledOnce();
});

it("does not mount the general form on a direct verification link", () => {
  render(() => <ProjectSettingsPage projectId="p" initialTab="verification" />);
  expect(screen.queryByLabelText("Draft")).toBeNull();
  expect(screen.getByText("Checklist")).toBeTruthy();
});
