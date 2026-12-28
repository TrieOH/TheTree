package moderation

import (
	"context"
	"uuid"

	"IdentityX/gen/db"
	"IdentityX/internal/keyedhash"
)

// KeepIdentities gives a ban the keyed hashes of every email and linked
// sign-in known of the banned account, so that they stay out once it's gone.
// It runs when the ban is made, and again right before the account is
// deleted, for whatever changed in between.
func KeepIdentities(ctx context.Context, queries *db.DB, hasher *keyedhash.Hasher, banID, actorID uuid.UUID) error {
	emails, err := queries.ListActorEmails(ctx, actorID)
	if err != nil {
		return err
	}
	linked, err := queries.ListExternalIdentitiesByActor(ctx, actorID)
	if err != nil {
		return err
	}
	hashes := make([]string, 0, len(emails)+len(linked))
	for _, email := range emails {
		hashes = append(hashes, hasher.Email(email))
	}
	for _, id := range linked {
		hashes = append(hashes, hasher.Identity(string(id.Provider), id.Subject))
	}
	err = queries.AddBanIdentities(ctx, db.AddBanIdentitiesParams{BanID: banID, Hashes: hashes})
	if err != nil {
		return err
	}
	return queries.CopyAcceptanceHashesToBan(ctx, db.CopyAcceptanceHashesToBanParams{BanID: banID, ActorID: actorID})
}
