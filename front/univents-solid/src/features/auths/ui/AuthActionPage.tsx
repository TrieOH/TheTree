import type { JSX } from "@solidjs/web";
import { Show, type ParentProps } from "solid-js";
import { AuthLayout, Heading } from "@trieoh/identityx-sdk-ts-solid";
import Logo from "@/shared/ui/Logo";

// Mirrors the structure ModernAuth renders for /auth (AuthLayout + centred
// logo + Heading) so every auth action page shares the SDK's look.
export function AuthActionPage(
  props: ParentProps<{ title?: string; description?: string; logoHome?: boolean }>,
): JSX.Element {
  return (
    <div class="*:pb-28">
      <AuthLayout>
        <div class="z-10 flex w-full max-w-md flex-col">
          <div class="text-center">
            <div class="mx-auto mb-8 w-32 md:w-40">
              <Logo
                home={props.logoHome ?? true}
                variant="complete"
                priority
                imgClassName="h-auto max-h-16 md:max-h-20"
              />
            </div>
          </div>
          <Show when={props.title}>
            <Heading
              compact={false}
              title={props.title ?? ""}
              subtitle={props.description ?? ""}
            />
          </Show>
          {props.children}
        </div>
      </AuthLayout>
    </div>
  );
}
