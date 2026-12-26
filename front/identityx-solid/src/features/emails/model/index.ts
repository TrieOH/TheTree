import {
  createSchema,
  minLength,
  Schema,
} from "@trieoh/front-core-solid/effect-schema";
import type { EmailTemplateKind } from "@trieoh/identityx-api/schemas";

export const emailTemplateSchema = createSchema(
  Schema.Struct({
    subject: Schema.String.pipe(
      minLength(1, { message: "Enter a subject line." }),
    ),
    body: Schema.String.pipe(
      minLength(1, { message: "Enter an email body." }),
    ),
  }),
);

/** The link IdentityX creates for each email. The API refuses a body without it. */
export const ACTION_LINK = "{{.ActionURL}}";

export interface EmailVariable {
  name: string;
  label: string;
  sample: string;
}

export interface EmailKindMeta {
  title: string;
  description: string;
  /** Whether the email is useless without its link. */
  needsLink: boolean;
  variables: readonly EmailVariable[];
}

const actionLink = (sample: string): EmailVariable => ({
  name: "ActionURL",
  label: "Action link",
  sample,
});
const project: readonly EmailVariable[] = [
  { name: "ProjectName", label: "Project name", sample: "Acme App" },
  { name: "ProjectDomain", label: "Project domain", sample: "app.example.com" },
];
const recipient: readonly EmailVariable[] = [
  { name: "Email", label: "Recipient’s email", sample: "user@example.com" },
  { name: "Expiry", label: "Minutes until the link expires", sample: "10" },
];

export const EMAIL_KIND_META: Record<EmailTemplateKind, EmailKindMeta> = {
  verify: {
    title: "Verify email",
    description: "Sent when someone signs up, to confirm their email address.",
    needsLink: true,
    variables: [
      actionLink("https://app.example.com/auth/verify?token=demo-token"),
      ...project,
      ...recipient,
    ],
  },
  reset: {
    title: "Reset password",
    description: "Sent when someone asks for a new password.",
    needsLink: true,
    variables: [
      actionLink("https://app.example.com/auth/reset?token=demo-token"),
      ...project,
      ...recipient,
    ],
  },
  tos: {
    title: "Terms of service",
    description: "Sent to every user when your terms of service change.",
    needsLink: false,
    variables: [
      ...project,
      { name: "TosVersion", label: "Terms version", sample: "2" },
      { name: "EffectiveDate", label: "Effective date", sample: "2027-02-01" },
      {
        name: "TosContent",
        label: "Full text of the terms",
        sample: "The updated terms, in full.",
      },
    ],
  },
};

export function starterTemplate(kind: EmailTemplateKind): string {
  const meta = EMAIL_KIND_META[kind];
  const message = meta.needsLink
    ? `      <p style="margin:0 0 24px;line-height:1.6;color:#52525b;">
        Use the button below to continue with {{.ProjectName}}.
      </p>
      <a href="${ACTION_LINK}" style="display:inline-block;padding:12px 20px;border-radius:8px;background:#18181b;color:#ffffff;font-size:14px;font-weight:600;text-decoration:none;">
        Continue
      </a>
      <p style="margin:24px 0 0;font-size:12px;color:#71717a;">
        If you didn't ask for this email, you can ignore it.
      </p>`
    : `      <p style="margin:0 0 24px;line-height:1.6;color:#52525b;">
        The terms of {{.ProjectName}} change on {{.EffectiveDate}}.
      </p>
      <div style="line-height:1.6;">{{.TosContent}}</div>`;
  return `<!doctype html>
<html>
  <body style="margin:0;padding:32px 16px;background:#f4f4f5;font-family:system-ui,sans-serif;color:#18181b;">
    <div style="max-width:520px;margin:0 auto;padding:32px;border:1px solid #e4e4e7;border-radius:12px;background:#ffffff;">
      <h1 style="margin:0 0 12px;font-size:20px;">${meta.title}</h1>
${message}
    </div>
  </body>
</html>`;
}

const CONDITION =
  /\{\{-?\s*if\s+\.(\w+)\s*-?\}\}((?:(?!\{\{-?\s*(?:if|end)\b)[\s\S])*)\{\{-?\s*end\s*-?\}\}/g;
const ELSE = /\{\{-?\s*else\s*-?\}\}/;
const VARIABLE = /\{\{-?\s*\.(\w+)\s*-?\}\}/g;

/**
 * Fills a template with sample values, close to what the API does with it:
 * `{{.Name}}` and `{{if .Name}}…{{else}}…{{end}}`. Anything else stays as it is.
 */
export function fillTemplate(
  template: string,
  kind: EmailTemplateKind,
  known: Record<string, string | undefined> = {},
): string {
  const values = new Map(
    EMAIL_KIND_META[kind].variables.map(({ name, sample }) => [
      name,
      known[name] || sample,
    ]),
  );
  let text = template;
  let before: string;
  do {
    before = text;
    text = text.replace(CONDITION, (_all, name: string, inner: string) => {
      const [then, otherwise = ""] = inner.split(ELSE);
      return values.has(name) ? then : otherwise;
    });
  } while (text !== before);
  return text.replace(VARIABLE, (all, name: string) => values.get(name) ?? all);
}

export function renderEmailPreview(
  body: string,
  kind: EmailTemplateKind,
  known?: Record<string, string | undefined>,
): string {
  const rendered = fillTemplate(body, kind, known);
  if (/<[a-z][\s\S]*>/i.test(rendered)) return rendered;
  const escaped = rendered
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
  return `<!doctype html><html><body style="font-family:system-ui,sans-serif;padding:20px;line-height:1.6;color:#171f2d;white-space:pre-wrap;margin:0">${escaped}</body></html>`;
}
