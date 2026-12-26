import { authStore } from "@trieoh/identityx-sdk-ts";
import { afterEach, expect, it } from "vitest";
import { requireAdminSession } from "@/features/auth/model/adminSession";

const location = { href: "/admin/projects/example/settings?tab=verification#legal" };
const initial = authStore.getSnapshot();

afterEach(() => authStore.set(initial));

it("waits for session restoration before admitting an authenticated deep link", async () => {
  authStore.set({ isInitializing: true, isAuthenticated: false });
  const navigation = requireAdminSession({ location });
  await Promise.resolve();
  authStore.set({ isInitializing: false, isAuthenticated: true });
  await expect(navigation).resolves.toBeUndefined();
});

it("redirects to sign-in after a failed restore and keeps the original destination", async () => {
  authStore.set({ isInitializing: true, isAuthenticated: false });
  const navigation = requireAdminSession({ location });
  authStore.reset();
  await expect(navigation).rejects.toMatchObject({
    options: { to: "/auth", replace: true, search: { redirect: location.href } },
  });
});

it("does not wait for another store update once the session is known", async () => {
  authStore.reset();
  await expect(requireAdminSession({ location })).rejects.toMatchObject({
    options: { to: "/auth" },
  });
  authStore.set({ isAuthenticated: true });
  await expect(requireAdminSession({ location })).resolves.toBeUndefined();
});
