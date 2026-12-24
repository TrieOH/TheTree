package moderation

import (
	"context"
	"uuid"

	"IdentityX/internal/keyedhash"
	"IdentityX/internal/sqlc"
)

// KeepIdentities gives a ban the keyed hashes of every email and linked
// sign-in known of the banned account, so that they stay out once it's gone.
// It runs when the ban is made, and again right before the account is
// deleted, for whatever changed in between.
func KeepIdentities(ctx context.Context, db *sqlc.DB, hasher *keyedhash.Hasher, banID, actorID uuid.UUID) error {
	emails, err := db.ListActorEmails(ctx, actorID)
	if err != nil {
		return err
	}
	linked, err := db.ListExternalIdentitiesByActor(ctx, actorID)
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
	err = db.AddBanIdentities(ctx, sqlc.AddBanIdentitiesParams{BanID: banID, Hashes: hashes})
	if err != nil {
		return err
	}
	return db.CopyAcceptanceHashesToBan(ctx, sqlc.CopyAcceptanceHashesToBanParams{BanID: banID, ActorID: actorID})
}
