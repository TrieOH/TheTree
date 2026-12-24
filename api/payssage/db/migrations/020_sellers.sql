-- +goose Up
-- The key the app's card form needs. It's public. Empty for sellers from
-- before, until they connect again.
ALTER TABLE seller_connections ADD COLUMN public_key TEXT NOT NULL DEFAULT '';

-- The app's own label for a connection, given back when it's done.
ALTER TABLE oauth_states ADD COLUMN reference TEXT NOT NULL DEFAULT '';

-- A payment whose seller left: nobody can read it at the provider any more.
ALTER TABLE intents ADD COLUMN unfollowed BOOLEAN NOT NULL DEFAULT false;

-- Events can be about a seller too. Every one so far was about a real payment.
ALTER TABLE webhook_events
    ALTER COLUMN intent_id DROP NOT NULL,
    ADD COLUMN sandbox BOOLEAN NOT NULL DEFAULT false;
UPDATE webhook_events e SET sandbox = true FROM intents i WHERE i.id = e.intent_id AND i.sandbox;

-- +goose Down
DELETE FROM webhook_events WHERE intent_id IS NULL;
ALTER TABLE webhook_events DROP COLUMN sandbox, ALTER COLUMN intent_id SET NOT NULL;
ALTER TABLE intents DROP COLUMN unfollowed;
ALTER TABLE oauth_states DROP COLUMN reference;
ALTER TABLE seller_connections DROP COLUMN public_key;
