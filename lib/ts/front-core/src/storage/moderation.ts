const DEFAULT_MODEL = "@cf/mistralai/mistral-small-3.1-24b-instruct";
const DEFAULT_PROMPT =
  "Does this image contain any explicit, violent, or inappropriate content? Reply with only 'safe' or 'unsafe'.";

interface ModerationInput {
  messages: {
    role: "user";
    content: (
      | { type: "text"; text: string }
      | { type: "image_url"; image_url: { url: string } }
    )[];
  }[];
  max_tokens: number;
  temperature: number;
}

export interface ImageModerationEnv {
  AI: { run(model: string, input: ModerationInput): Promise<unknown> };
  STORAGE_IMAGE_MODERATION_MODEL?: string;
  STORAGE_IMAGE_MODERATION_PROMPT?: string;
}

export function moderationVerdict(output: unknown): "safe" | "unsafe" | "unknown" {
  const result = output as { response?: unknown; description?: unknown } | null;
  const text = String(result?.response ?? result?.description ?? "").trim().toLowerCase();
  if (text.startsWith("safe")) return "safe";
  if (text.startsWith("unsafe")) return "unsafe";
  return "unknown";
}

export async function moderateImage(image: Blob, env: ImageModerationEnv) {
  const bytes = new Uint8Array(await image.arrayBuffer());
  let binary = "";
  for (let offset = 0; offset < bytes.length; offset += 0x8000) {
    binary += String.fromCharCode(...bytes.subarray(offset, offset + 0x8000));
  }
  return moderationVerdict(await env.AI.run(
    env.STORAGE_IMAGE_MODERATION_MODEL?.trim() || DEFAULT_MODEL,
    {
      messages: [{
        role: "user",
        content: [
          { type: "text", text: env.STORAGE_IMAGE_MODERATION_PROMPT?.trim() || DEFAULT_PROMPT },
          { type: "image_url", image_url: { url: `data:${image.type || "image/webp"};base64,${btoa(binary)}` } },
        ],
      }],
      max_tokens: 5,
      temperature: 0,
    },
  ));
}
