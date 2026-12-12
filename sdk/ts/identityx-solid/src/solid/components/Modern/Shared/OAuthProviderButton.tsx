import { createComponent } from "solid-js";
import {
  DefaultOAuthProviderButton,
  type OAuthProviderButtonProps,
} from "./DefaultOAuthProviderButton";
import { useAuthUI } from "./ui";

export type { OAuthProviderButtonProps };

export function OAuthProviderButton(props: OAuthProviderButtonProps) {
  const ui = useAuthUI();
  return createComponent(ui.components.OAuthProviderButton ?? DefaultOAuthProviderButton, props);
}
