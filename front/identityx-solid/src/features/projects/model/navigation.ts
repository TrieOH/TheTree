import Settings from "~icons/lucide/settings";
import Actors from "~icons/lucide/component";
import Users from "~icons/lucide/users";
import Key from "~icons/lucide/key-round";
import Chain from "~icons/lucide/link-2";
import Contact from "~icons/lucide/contact";
import Mail from "~icons/lucide/mail";
import Globe from "~icons/lucide/globe";
import FileText from "~icons/lucide/file-text";

export type ProjectSectionRoute =
  | "/admin/projects/$projectID/actors"
  | "/admin/projects/$projectID/members"
  | "/admin/projects/$projectID/api-keys"
  | "/admin/projects/$projectID/oauth"
  | "/admin/projects/$projectID/profiles"
  | "/admin/projects/$projectID/emails"
  | "/admin/projects/$projectID/domain"
  | "/admin/projects/$projectID/settings"
  | "/admin/projects/$projectID/tos";

export const projectSections: {
  title: string;
  items: {
    id: string;
    label: string;
    icon: typeof Actors;
    to: ProjectSectionRoute;
  }[];
}[] = [
  {
    title: "Access",
    items: [
      {
        id: "actors",
        label: "Actors",
        icon: Actors,
        to: "/admin/projects/$projectID/actors",
      },
      {
        id: "members",
        label: "Members",
        icon: Users,
        to: "/admin/projects/$projectID/members",
      },
      {
        id: "api-keys",
        label: "API keys",
        icon: Key,
        to: "/admin/projects/$projectID/api-keys",
      },
    ],
  },
  {
    title: "Configuration",
    items: [
      {
        id: "settings",
        label: "Settings",
        icon: Settings,
        to: "/admin/projects/$projectID/settings",
      },
      {
        id: "oauth",
        label: "OAuth",
        icon: Chain,
        to: "/admin/projects/$projectID/oauth",
      },
      {
        id: "profiles",
        label: "Profiles",
        icon: Contact,
        to: "/admin/projects/$projectID/profiles",
      },
      {
        id: "emails",
        label: "Emails",
        icon: Mail,
        to: "/admin/projects/$projectID/emails",
      },
      {
        id: "domain",
        label: "Domain",
        icon: Globe,
        to: "/admin/projects/$projectID/domain",
      },
      {
        id: "tos",
        label: "Terms of service",
        icon: FileText,
        to: "/admin/projects/$projectID/tos",
      },
    ],
  },
];

export const projectItems = projectSections.flatMap((section) => section.items);
