package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"uuid"
	"wspr/internal/wsprcrypto"
)

type tomlConfig struct {
	URL     string
	Project string
	Env     string
}

type savedCreds struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "login":
		err = cmdLogin(args)
	case "projects":
		err = cmdProjects(args)
	case "envs":
		err = cmdEnvs(args)
	case "set":
		err = cmdSet(args)
	case "list":
		err = cmdList(args)
	case "import":
		err = cmdImport(args)
	case "keys":
		err = cmdKeys(args)
	case "invites":
		err = cmdInvites(args)
	case "idx":
		err = cmdIdx(args)
	case "run":
		err = cmdRun(args)
	case "-h", "--help", "help":
		usage()
		return
	default:
		err = fmt.Errorf("unknown command %q", cmd)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "wspr: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Print(`wspr — self-hosted secret manager CLI

Usage:
  wspr login --url <url> --email <email> --password <password>
  wspr projects create <slug> [name]
  wspr envs create <slug> [name]
  wspr set <KEY=VALUE> | <KEY> <VALUE>
  wspr list
  wspr import <file.env>
  wspr keys create <name>
  wspr keys revoke <key-id>
  wspr invites create <email> <role>
  wspr idx connect --idx-url <url> --admin-email <email> --admin-password <pass>
  wspr run [--url <url>] -- <command> [args...]

Reads defaults (url, project, env) from .wspr.toml in the current directory.
`)
}

func loadToml() tomlConfig {
	var cfg tomlConfig
	f, err := os.Open(".wspr.toml")
	if err != nil {
		return cfg
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "[") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch k {
		case "url":
			cfg.URL = strings.TrimRight(v, "/")
		case "project":
			cfg.Project = v
		case "env":
			cfg.Env = v
		}
	}
	return cfg
}

func credsPath() string {
	if p := os.Getenv("WSPR_CREDS_FILE"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	}
	return filepath.Join(dir, "wspr", "credentials.json")
}

func loadCreds() savedCreds {
	var c savedCreds
	b, err := os.ReadFile(credsPath())
	if err == nil {
		_ = json.Unmarshal(b, &c)
	}
	if tok := os.Getenv("WSPR_TOKEN"); tok != "" {
		c.Token = tok
	}
	if u := os.Getenv("WSPR_URL"); u != "" {
		c.URL = strings.TrimRight(u, "/")
	}
	return c
}

func saveCreds(c savedCreds) error {
	p := credsPath()
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

func resolveContext(flagURL, flagProject, flagEnv string) (url, project, env, token string, err error) {
	tc := loadToml()
	cr := loadCreds()
	url = firstNonEmpty(flagURL, os.Getenv("WSPR_URL"), tc.URL, cr.URL, "http://127.0.0.1:8084")
	url = strings.TrimRight(url, "/")
	project = firstNonEmpty(flagProject, os.Getenv("WSPR_PROJECT"), tc.Project)
	env = firstNonEmpty(flagEnv, os.Getenv("WSPR_ENV"), tc.Env)
	token = cr.Token
	return url, project, env, token, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func apiCall(method, url, token string, body any, out any) error {
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out != nil && len(raw) > 0 {
		return json.Unmarshal(raw, out)
	}
	return nil
}

func cmdLogin(args []string) error {
	fs := flag.NewFlagSet("login", flag.ContinueOnError)
	u := fs.String("url", "", "WSPR API URL")
	email := fs.String("email", "", "admin email")
	password := fs.String("password", "", "admin password")
	if err := fs.Parse(args); err != nil {
		return err
	}
	baseURL, _, _, _, _ := resolveContext(*u, "", "")
	if *email == "" || *password == "" {
		return errors.New("usage: wspr login --email <email> --password <password> [--url <url>]")
	}
	var res struct {
		Token     string `json:"token"`
		ExpiresAt string `json:"expires_at"`
	}
	if err := apiCall(http.MethodPost, baseURL+"/admin/login", "", map[string]string{
		"email":    *email,
		"password": *password,
	}, &res); err != nil {
		return err
	}
	if err := saveCreds(savedCreds{URL: baseURL, Token: res.Token}); err != nil {
		return err
	}
	fmt.Printf("logged in to %s (expires %s)\n", baseURL, res.ExpiresAt)
	return nil
}

func cmdProjects(args []string) error {
	if len(args) < 2 || args[0] != "create" {
		return errors.New("usage: wspr projects create <slug> [name]")
	}
	slug := args[1]
	name := slug
	if len(args) >= 3 {
		name = args[2]
	}
	baseURL, _, _, tok, _ := resolveContext("", "", "")
	var out map[string]any
	if err := apiCall(http.MethodPost, baseURL+"/projects", tok, map[string]string{
		"slug": slug,
		"name": name,
	}, &out); err != nil {
		return err
	}
	fmt.Printf("created project %s (%v)\n", slug, out["id"])
	return nil
}

func cmdEnvs(args []string) error {
	fs := flag.NewFlagSet("envs", flag.ContinueOnError)
	proj := fs.String("project", "", "project slug")
	if len(args) < 2 || args[0] != "create" {
		return errors.New("usage: wspr envs create [--project <slug>] <env-slug> [name]")
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) < 1 {
		return errors.New("missing environment slug")
	}
	slug := rest[0]
	name := slug
	if len(rest) >= 2 {
		name = rest[1]
	}
	baseURL, project, _, tok, _ := resolveContext("", *proj, "")
	if project == "" {
		return errors.New("project not set (set in .wspr.toml or --project)")
	}
	var out map[string]any
	if err := apiCall(http.MethodPost, baseURL+"/projects/"+project+"/environments", tok, map[string]string{
		"slug": slug,
		"name": name,
	}, &out); err != nil {
		return err
	}
	fmt.Printf("created environment %s/%s (%v)\n", project, slug, out["id"])
	return nil
}

func cmdSet(args []string) error {
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	proj := fs.String("project", "", "project slug")
	env := fs.String("env", "", "environment slug")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	var k, v string
	switch len(rest) {
	case 1:
		var ok bool
		k, v, ok = strings.Cut(rest[0], "=")
		if !ok || k == "" {
			return errors.New("usage: wspr set KEY=VALUE or wspr set KEY VALUE")
		}
	case 2:
		k, v = rest[0], rest[1]
	default:
		return errors.New("usage: wspr set KEY=VALUE or wspr set KEY VALUE")
	}
	baseURL, project, envSlug, tok, _ := resolveContext("", *proj, *env)
	if project == "" || envSlug == "" {
		return errors.New("project and env are required (via .wspr.toml or --project/--env)")
	}
	var out map[string]any
	if err := apiCall(http.MethodPut, fmt.Sprintf("%s/projects/%s/environments/%s/secrets/%s", baseURL, project, envSlug, k), tok, map[string]string{
		"value": v,
	}, &out); err != nil {
		return err
	}
	fmt.Printf("set %s in %s/%s\n", k, project, envSlug)
	return nil
}

func cmdList(args []string) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	proj := fs.String("project", "", "project slug")
	env := fs.String("env", "", "environment slug")
	showValues := fs.Bool("values", false, "print values")
	if err := fs.Parse(args); err != nil {
		return err
	}
	baseURL, project, envSlug, tok, _ := resolveContext("", *proj, *env)
	if project == "" || envSlug == "" {
		return errors.New("project and env are required (via .wspr.toml or --project/--env)")
	}
	var out struct {
		Items []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"items"`
	}
	if err := apiCall(http.MethodGet, fmt.Sprintf("%s/projects/%s/environments/%s/secrets", baseURL, project, envSlug), tok, nil, &out); err != nil {
		return err
	}
	for _, item := range out.Items {
		if *showValues {
			fmt.Printf("%s=%s\n", item.Name, item.Value)
		} else {
			fmt.Println(item.Name)
		}
	}
	return nil
}

func cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	proj := fs.String("project", "", "project slug")
	env := fs.String("env", "", "environment slug")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 1 {
		return errors.New("usage: wspr import <file.env>")
	}
	baseURL, project, envSlug, tok, _ := resolveContext("", *proj, *env)
	if project == "" || envSlug == "" {
		return errors.New("project and env are required (via .wspr.toml or --project/--env)")
	}
	f, err := os.Open(rest[0])
	if err != nil {
		return err
	}
	defer f.Close()
	secrets := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		// Strip inline comments on unquoted values
		if !strings.HasPrefix(v, `"`) && !strings.HasPrefix(v, `'`) {
			if idx := strings.Index(v, " #"); idx >= 0 {
				v = strings.TrimSpace(v[:idx])
			}
		} else {
			v = strings.Trim(v, `"'`)
		}
		if k != "" {
			secrets[k] = v
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	var out struct {
		Count   int   `json:"count"`
		Version int64 `json:"version"`
	}
	if err := apiCall(http.MethodPost, fmt.Sprintf("%s/projects/%s/environments/%s/secrets/import", baseURL, project, envSlug), tok, map[string]any{
		"secrets": secrets,
	}, &out); err != nil {
		return err
	}
	fmt.Printf("imported %d secrets into %s/%s (version %d)\n", out.Count, project, envSlug, out.Version)
	return nil
}

func cmdKeys(args []string) error {
	if len(args) < 1 {
		return errors.New("usage: wspr keys create <name> | wspr keys revoke <key-id>")
	}
	sub := args[0]
	fs := flag.NewFlagSet("keys "+sub, flag.ContinueOnError)
	proj := fs.String("project", "", "project slug")
	env := fs.String("env", "", "environment slug")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	rest := fs.Args()
	baseURL, project, envSlug, tok, _ := resolveContext("", *proj, *env)
	if project == "" || envSlug == "" {
		return errors.New("project and env are required (via .wspr.toml or --project/--env)")
	}
	switch sub {
	case "create":
		if len(rest) != 1 {
			return errors.New("usage: wspr keys create <name>")
		}
		var out struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			RawKey string `json:"raw_key"`
		}
		if err := apiCall(http.MethodPost, fmt.Sprintf("%s/projects/%s/environments/%s/keys", baseURL, project, envSlug), tok, map[string]string{
			"name": rest[0],
		}, &out); err != nil {
			return err
		}
		fmt.Printf("id=%s\nkey=%s\n", out.ID, out.RawKey)
		return nil
	case "revoke":
		if len(rest) != 1 {
			return errors.New("usage: wspr keys revoke <key-id>")
		}
		var out struct {
			ID        string `json:"id"`
			RevokedAt string `json:"revoked_at"`
		}
		if err := apiCall(http.MethodPost, fmt.Sprintf("%s/projects/%s/environments/%s/keys/%s/revoke", baseURL, project, envSlug, rest[0]), tok, nil, &out); err != nil {
			return err
		}
		fmt.Printf("revoked %s at %s\n", out.ID, out.RevokedAt)
		return nil
	default:
		return fmt.Errorf("unknown keys subcommand %q", sub)
	}
}

func cmdInvites(args []string) error {
	if len(args) < 1 || args[0] != "create" {
		return errors.New("usage: wspr invites create <email> <read|write|manage>")
	}
	fs := flag.NewFlagSet("invites create", flag.ContinueOnError)
	proj := fs.String("project", "", "project slug")
	env := fs.String("env", "", "environment slug")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	rest := fs.Args()
	if len(rest) != 2 {
		return errors.New("usage: wspr invites create <email> <read|write|manage>")
	}
	baseURL, project, envSlug, tok, _ := resolveContext("", *proj, *env)
	if project == "" || envSlug == "" {
		return errors.New("project and env are required (via .wspr.toml or --project/--env)")
	}
	var out struct {
		ID    string `json:"id"`
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := apiCall(http.MethodPost, fmt.Sprintf("%s/projects/%s/environments/%s/invites", baseURL, project, envSlug), tok, map[string]string{
		"email": rest[0],
		"role":  rest[1],
	}, &out); err != nil {
		return err
	}
	fmt.Printf("invited %s to %s/%s as %s (%s)\n", out.Email, project, envSlug, out.Role, out.ID)
	return nil
}

func cmdIdx(args []string) error {
	if len(args) < 1 || args[0] != "connect" {
		return errors.New("usage: wspr idx connect --idx-url <url> --admin-email <email> --admin-password <pass> [--org-id <uuid>] [--project-name WSPR]")
	}
	fs := flag.NewFlagSet("idx connect", flag.ContinueOnError)
	idxURL := fs.String("idx-url", "http://127.0.0.1:8080", "IdentityX base URL")
	issuer := fs.String("issuer", "", "Expected JWT issuer (defaults to idx-url or IDX configured issuer)")
	idxEmail := fs.String("admin-email", "", "IdentityX admin email")
	idxPass := fs.String("admin-password", "", "IdentityX admin password")
	projName := fs.String("project-name", "WSPR", "IdentityX project name")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *idxEmail == "" || *idxPass == "" {
		return errors.New("--admin-email and --admin-password are required")
	}
	idxBase := strings.TrimRight(*idxURL, "/")
	wsprURL, _, _, wsprTok, _ := resolveContext("", "", "")

	// 1. Login to IDX as platform admin (no project_id -> platform scope).
	var loginRes struct {
		AccessToken string `json:"access_token"`
	}
	if err := apiCall(http.MethodPost, idxBase+"/auth/login", "", map[string]string{
		"email":    *idxEmail,
		"password": *idxPass,
	}, &loginRes); err != nil {
		return fmt.Errorf("idx login: %w", err)
	}
	idxTok := loginRes.AccessToken

	// 2. Create project in IDX.
	var proj struct {
		ID string `json:"id"`
	}
	if err := apiCall(http.MethodPost, idxBase+"/projects", idxTok, map[string]string{
		"name":       *projName,
		"brand_slug": "wspr",
	}, &proj); err != nil {
		return fmt.Errorf("idx create project: %w", err)
	}

	// 3. Create service account actor in that project.
	var svcActor struct {
		ID string `json:"id"`
	}
	if err := apiCall(http.MethodPost, idxBase+"/projects/"+proj.ID+"/actors", idxTok, map[string]any{
		"auth_method": "api_key",
		"type":        "service",
		"email":       "wspr-svc@wspr.local",
	}, &svcActor); err != nil {
		return fmt.Errorf("idx create service actor: %w", err)
	}

	// 4. Create API key bound to that service account.
	var keyRes struct {
		RawKey string `json:"raw_key"`
	}
	if err := apiCall(http.MethodPost, idxBase+"/projects/"+proj.ID+"/api_keys", idxTok, map[string]any{
		"subject_id": svcActor.ID,
		"name":       "wspr-server",
		"env":        "production",
	}, &keyRes); err != nil {
		return fmt.Errorf("idx create api key: %w", err)
	}

	iss := *issuer
	if iss == "" {
		iss = idxBase
	}
	jwksURL := idxBase + "/.well-known/jwks.json?project_id=" + proj.ID

	// 5. Save IDX config into WSPR (takes effect immediately without restart).
	var saved map[string]any
	if err := apiCall(http.MethodPut, wsprURL+"/idx/config", wsprTok, map[string]any{
		"issuer":           iss,
		"jwks_url":         jwksURL,
		"project_id":       proj.ID,
		"service_actor_id": svcActor.ID,
		"api_key":          keyRes.RawKey,
	}, &saved); err != nil {
		return fmt.Errorf("wspr save idx config: %w", err)
	}
	fmt.Printf("connected WSPR to IDX: project_id=%s service_actor_id=%s issuer=%s\n", proj.ID, svcActor.ID, iss)
	return nil
}

func cmdRun(args []string) error {
	// Split at "--" so target process flags aren't parsed by wspr.
	var flagArgs, cmdArgs []string
	for i, a := range args {
		if a == "--" {
			flagArgs = args[:i]
			cmdArgs = args[i+1:]
			break
		}
	}
	if len(cmdArgs) == 0 {
		return errors.New("usage: wspr run [--url <url>] [--timeout 30s] -- <command> [args...]")
	}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	u := fs.String("url", "", "WSPR API or Edge URL")
	timeout := fs.Duration("timeout", 30*time.Second, "max wait for WSPR cold start")
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}

	rawKey := os.Getenv("WSPR_KEY")
	if rawKey == "" {
		return errors.New("WSPR_KEY environment variable is required")
	}
	_, bundleKey, err := wsprcrypto.DeriveServiceKey(rawKey)
	if err != nil {
		return err
	}

	baseURL, _, _, _, _ := resolveContext(*u, "", "")
	bundle, err := fetchBundleWithRetry(baseURL+"/bundle", rawKey, *timeout)
	if err != nil {
		return err
	}
	secrets, err := wsprcrypto.OpenBundle(bundleKey, bundle.KeyID, bundle.Version, bundle.Nonce, bundle.Ciphertext)
	if err != nil {
		return fmt.Errorf("decrypt bundle: %w", err)
	}

	binPath, err := exec.LookPath(cmdArgs[0])
	if err != nil {
		return fmt.Errorf("lookup %q: %w", cmdArgs[0], err)
	}

	// Build child env: inherit current env (stripping WSPR_KEY), overlay decrypted secrets.
	envMap := map[string]string{}
	for _, kv := range os.Environ() {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "WSPR_KEY" {
			continue
		}
		envMap[k] = v
	}
	for k, v := range secrets {
		envMap[k] = v
	}
	childEnv := make([]string, 0, len(envMap))
	for k, v := range envMap {
		childEnv = append(childEnv, k+"="+v)
	}

	// Replace ourselves with the target process so signals and exit codes pass through.
	return syscall.Exec(binPath, cmdArgs, childEnv)
}

type bundleResponse struct {
	KeyID      uuid.UUID `json:"key_id"`
	Version    int64     `json:"version"`
	Nonce      string    `json:"nonce"`
	Ciphertext string    `json:"ciphertext"`
}

func fetchBundleWithRetry(url, rawKey string, maxWait time.Duration) (*bundleResponse, error) {
	deadline := time.Now().Add(maxWait)
	client := &http.Client{Timeout: 8 * time.Second}
	backoff := 250 * time.Millisecond
	var lastErr error

	for attempt := 1; ; attempt++ {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("X-API-Key", rawKey)
		resp, err := client.Do(req)
		if err == nil {
			raw, readErr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if readErr == nil && resp.StatusCode == http.StatusOK {
				var b bundleResponse
				if err := json.Unmarshal(raw, &b); err != nil {
					return nil, fmt.Errorf("decode bundle: %w", err)
				}
				return &b, nil
			}
			// Permanent client errors (401/403/404) should fail fast without waiting 30s.
			if resp.StatusCode >= 400 && resp.StatusCode < 500 && resp.StatusCode != http.StatusTooManyRequests {
				return nil, fmt.Errorf("WSPR rejected key (HTTP %d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
			}
			lastErr = fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		} else {
			lastErr = err
		}

		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out after %s waiting for WSPR at %s (last error: %v)", maxWait, url, lastErr)
		}
		sleepFor := backoff
		if rem := time.Until(deadline); sleepFor > rem {
			sleepFor = rem
		}
		time.Sleep(sleepFor)
		if backoff < 2*time.Second {
			backoff *= 2
		}
	}
}
