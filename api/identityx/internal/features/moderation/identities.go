package moderation

import (
	"context"
	"uuid"

	"IdentityX/internal/keyedhash"
	"IdentityX/ports"
)

// KeepIdentities gives a ban the keyed hashes of every email and linked
// sign-in known of the banned account, so that they stay out once it's gone.
// It runs when the ban is made, and again right before the account is
// deleted, for whatever changed in between.
func KeepIdentities(ctx context.Context, store ports.BanIdentityStore, hasher *keyedhash.Hasher, banID, actorID uuid.UUID) error {
	emails, err := store.KnownEmails(ctx, actorID)
	if err != nil {
		return err
	}
	linked, err := store.LinkedIdentities(ctx, actorID)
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
	return store.AddHashes(ctx, banID, actorID, hashes)
}
