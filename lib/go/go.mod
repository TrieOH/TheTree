module lib

go 1.27.5

require (
	github.com/golang-jwt/jwt/v5 v5.4.0
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.3
	golang.org/x/crypto v0.62.0
	golang.org/x/oauth2 v0.38.0
)

require (
	cloud.google.com/go/compute/metadata v0.9.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/TrieOH/TheTree/sdk/go/IdentityX => ../../sdk/go/IdentityX
