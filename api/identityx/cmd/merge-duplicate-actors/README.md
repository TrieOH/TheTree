# merge-duplicate-actors

One-off for ADR-0027 (one human account per email per scope). Before it,
IdentityX created one actor per sign-in method, so the same person could
hold a password actor and a Google actor with the same email in one scope.
Migration `027_unified_human_accounts.sql` builds a unique index on
`(LOWER(email), project_id) WHERE type = 'human'` and **refuses to run while
such duplicates exist**. This command merges them first.

Production had 16 duplicate pairs, all in the Univents project
`01a00284-7b25-7f91-8e29-bdf7b4708fba`, and none on the platform.

## What it does

For each group of human actors sharing `(LOWER(email), project_id)`:

1. **Survivor**: the earliest-verified actor; if none is verified, the
   earliest-created one; the id breaks a tie. Every other actor in the group
   is a secondary.
2. **Univents**: every column holding an IdentityX actor id (`events.owner_id`,
   `event_members.user_id`, `editions.created_by`,
   `registrations.purchaser_id`, `registrations.attendee_user_id`,
   `purchases.purchaser_id`, `product_purchases.purchaser_id`,
   `product_purchases.recipient_id`, `certifications.user_id`,
   `cert_emission_errors.user_id`, `badge_emissions.user_id`,
   `signatures.created_by`, `signatures.signatory_user_id`,
   `signature_requests.created_by`, `signature_requests.signatory_user_id`,
   `ws_tokens.user_id`) is repointed from each secondary to the survivor.
   On a unique clash a `ws_tokens` row is dropped and an `event_members` row
   is soft-deleted (the survivor's membership stays); any other clash (two
   active registrations for one edition, two certificates for one program)
   stops the run and names the row, so a person resolves it and reruns.
3. **IdentityX**:
   - the survivor takes the password of the first *verified* secondary when
     it has none; an unverified secondary's password is never carried over
     (nobody proved the email, the same rule as the OAuth auto-link);
   - `last_login_at` becomes the latest of the group; metadata merges with
     the survivor's keys winning; one active member keeps the account
     active (`deactivated_at`);
   - a secondary's identity for a provider the survivor already has is
     dropped (one identity per provider per actor);
   - every foreign key onto `actors(id)` (found in the live schema, so it
     works at any migration level from 020 on) is repointed; a row that
     clashes with one the survivor already has (its profile, its
     membership in the same organization, ...) is dropped in favour of the
     survivor's;
   - the secondaries are deleted.

It is a **dry run by default**: everything runs inside one transaction per
database and is rolled back, after printing the plan (each group, the
survivor and why, the secondaries, the password carry-over) and the row
counts per table. `-apply` commits Univents first, then IdentityX: if the
IdentityX commit fails, Univents only points at survivors, which still
exist, and a rerun finishes the merge. A rerun after a successful apply
finds nothing to do.

## Run order (production)

1. Make sure no deploy is in flight, and pick a quiet moment: a secondary's
   access token keeps verifying downstream until it expires (refresh fails
   once the actor is gone), and a request made with it in that window could
   write the old id into Univents again. Rerun the dry run after the access
   token lifetime if that matters.
2. Dry run and read the plan:

   ```sh
   cd api/identityx
   IDENTITYX_DATABASE_URL=... UNIVENTS_DATABASE_URL=... \
     go run ./cmd/merge-duplicate-actors
   ```

   Add `-project <uuid>` to limit it to one project. Resolve any clash it
   reports, then dry run again.
3. Apply:

   ```sh
   IDENTITYX_DATABASE_URL=... UNIVENTS_DATABASE_URL=... \
     go run ./cmd/merge-duplicate-actors -apply
   ```

4. Deploy IdentityX with migration 027. If a duplicate slipped in between
   steps 3 and 4, the migration fails with the count and the deploy stops;
   run step 3 again and redeploy.

`-skip-univents` runs without a Univents URL; only use it when Univents can
hold none of the merged actors (for example a scope Univents does not use).
