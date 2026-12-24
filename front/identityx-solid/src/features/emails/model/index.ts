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

export interface EmailKindMeta {
  title: string;
  description: string;
  variables: readonly { token: string; sample: string }[];
}

export const EMAIL_KIND_META: Record<EmailTemplateKind, EmailKindMeta> = {
  verify: {
    title: "Verify email",
    description: "Sent when a new actor signs up and needs to confirm their email address.",
    variables: [
      { token: "{{.Link}}", sample: "https://app.example.com/auth/verify?token=demo-token" },
      { token: "{{.ProjectName}}", sample: "Acme App" },
    ],
  },
  reset: {
    title: "Reset password",
    description: "Sent when an actor requests a password reset link.",
    variables: [
      { token: "{{.Link}}", sample: "https://app.example.com/auth/reset?token=demo-token" },
      { token: "{{.ProjectName}}", sample: "Acme App" },
    ],
  },
  tos: {
    title: "Terms of service",
    description: "Sent when actors need to review or accept updated terms of service.",
    variables: [
      { token: "{{.Link}}", sample: "https://app.example.com/terms" },
      { token: "{{.ProjectName}}", sample: "Acme App" },
    ],
  },
};

export function renderEmailPreview(
  body: string,
  kind: EmailTemplateKind,
): string {
  const meta = EMAIL_KIND_META[kind];
  let rendered = body;
  for (const variable of meta.variables) {
    rendered = rendered.replaceAll(variable.token, variable.sample);
  }
  const isHtml = /<[a-z][\s\S]*>/i.test(rendered);
  if (isHtml) return rendered;
  const escaped = rendered
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;");
  return `<!doctype html><html><body style="font-family:system-ui,sans-serif;padding:20px;line-height:1.6;color:#171f2d;white-space:pre-wrap;margin:0">${escaped}</body></html>`;
}
