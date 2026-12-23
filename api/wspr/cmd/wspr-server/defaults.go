package main

import "os"

// setDefaults fills in what the kit requires but is the same for every WSPR,
// so whoever hosts one doesn't have to. What's already set stays.
func setDefaults() error {
	for name, value := range map[string]string{
		"APP_NAME":             "WSPR",
		"CORS_ALLOWED_ORIGINS": os.Getenv("API_URL"),                                // itself, so no other site
		"CORS_ALLOWED_HEADERS": "Content-Type,X-Request-ID,Authorization,X-API-Key", // as in .example.env
	} {
		if os.Getenv(name) != "" {
			continue
		}
		err := os.Setenv(name, value)
		if err != nil {
			return err
		}
	}
	return nil
}
