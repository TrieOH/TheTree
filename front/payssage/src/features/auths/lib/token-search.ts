import z from "zod";

/** Search of the pages opened from a link sent by email. */
export const tokenSearchSchema = z.object({
  token: z.string().optional().catch(undefined),
});

export const INCOMPLETE_LINK =
  "This link is incomplete. Open it again from the email.";
