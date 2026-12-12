import { useAuthUI } from "./ui";
import { Divider } from "./Misc";

export function OAuthDivider() {
  const ui = useAuthUI();
  return <Divider label={ui.text.or} />;
}
