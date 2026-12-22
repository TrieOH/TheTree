import { Schema } from "@trieoh/front-core-solid/effect-schema";

const isText = Schema.is(Schema.String);
const isRecord = Schema.is(Schema.Record(Schema.String, Schema.Unknown));

export function profileText(value: unknown) {
  return isText(value) ? value.trim() : "";
}

export function socialFields(value: unknown): Record<string, string> {
  if (!isRecord(value)) return {};
  const socials: Record<string, string> = {};
  for (const [key, field] of Object.entries(value)) {
    const text = profileText(field);
    if (text) socials[key] = text;
  }
  return socials;
}

export function profileFields(fields: Record<string, unknown>) {
  return {
    name: profileText(fields.display_name) || profileText(fields.name),
    description:
      profileText(fields.description) ||
      profileText(fields.bio) ||
      profileText(fields.aboutMe),
    location: profileText(fields.location),
    website: profileText(fields.website),
    contact_email: profileText(fields.contact_email),
    socials: socialFields(fields.socials),
  };
}
