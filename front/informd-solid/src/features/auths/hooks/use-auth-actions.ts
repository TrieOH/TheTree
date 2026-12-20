import { useNavigate, useRouter } from "@tanstack/solid-router";
import { useQueryClient, type RouterSession } from "@trieoh/front-core-solid";
import { useAuth } from "@trieoh/identityx-sdk-ts-solid";
import { toast } from "@trieoh/ui-solid";

const safeRedirect = (target?: string) =>
  target?.startsWith("/") && !target.startsWith("//") ? target : "/admin";

export function useAuthActions() {
  const { auth } = useAuth();
  const queryClient = useQueryClient();
  const router = useRouter();
  const navigate = useNavigate();

  const updateAuthState = (isAuthenticated: boolean) => {
    const context = router.options.context as { session?: RouterSession };
    const current = context.session;
    if (!current) return false;
    router.update({
      context: { ...context, session: { ...current, isAuthenticated } },
    });
    return true;
  };

  const handleLoginSuccess = async (redirect?: string) => {
    if (!updateAuthState(true)) {
      toast.error("Auth Initialization Failed");
      return;
    }
    queryClient.clear();
    await navigate({ href: safeRedirect(redirect), replace: true });
    toast.success("Login successful!");
  };

  const handleLogout = async () => {
    const response = await auth.logout();
    if (!response.success) {
      toast.error("Auth action failed");
      return;
    }
    updateAuthState(false);
    await navigate({ to: "/", search: {}, replace: true });
    // Only once the admin is gone, so its queries don't refetch signed out.
    queryClient.clear();
    toast.success("Logout successful!");
  };

  return { handleLoginSuccess, handleLogout };
}
