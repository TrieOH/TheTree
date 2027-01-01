package projects_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"IdentityX/gen/db"
	"IdentityX/internal/testsetup"
	"IdentityX/internal/testsetup/api"
	"IdentityX/models"

	"github.com/TrieOH/ts/kit/telemetry"
)

func TestLegalIdentity(t *testing.T) {
	f := api.New(t)
	var logs bytes.Buffer
	was := *telemetry.Log()
	*telemetry.Log() = *slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	t.Cleanup(func() { *telemetry.Log() = was })

	_, token := f.SignUp(t, "maker@example.com")
	admin, adminToken := f.SignUp(t, "admin@example.com")
	project := api.DecodeAs[models.Project](t, f.CreateProject(t, token, "identified",
		`,"legal_name":"Ana Example","tax_id":"`+exampleCPF+`"`), http.StatusCreated)
	api.Must(t, "add admin", f.DB.AddProjectMember(t.Context(), db.AddProjectMemberParams{
		ProjectID: project.ID,
		ActorID:   admin.ID,
		Role:      models.ProjectRoleAdmin,
		Metadata:  json.RawMessage(`{}`),
	}))
	path := "/projects/" + project.ID.String() + "/legal-identity"

	rec := f.Do(t, http.MethodGet, path, token, "")
	api.WantProblem(t, rec, http.StatusOK, `"tax_id":"***.***.*77-35"`)
	api.WantProblem(t, rec, http.StatusOK, `"legal_name":"Ana Example"`)
	api.WantProblem(t, f.Do(t, http.MethodGet, path, adminToken, ""), http.StatusForbidden, "insufficient-role")
	api.WantProblem(t, f.Do(t, http.MethodPut, path, adminToken, `{"legal_name":"X","tax_id":"`+exampleCNPJ+`"}`), http.StatusForbidden, "insufficient-role")

	stored := f.Scalar(t, `SELECT encrypted_tax_id FROM project_legal_identities WHERE project_id = $1`, project.ID)
	opened, err := testsetup.Vault.DecryptPrivateKey(stored)
	api.Must(t, "open", err)
	if string(opened) != "11144477735" || strings.Contains(stored, "11144477735") {
		t.Errorf("stored as %q", stored)
	}

	api.WantProblem(t, f.Do(t, http.MethodPut, path, token, `{"legal_name":"X","tax_id":"111.444.777-00"}`), http.StatusBadRequest, "valid CPF or CNPJ")
	api.WantProblem(t, f.Do(t, http.MethodPut, path, token, `{"legal_name":"Acme Ltda","tax_id":"`+exampleCNPJ+`"}`), http.StatusOK, `"tax_id":"**.***.***/01DE-35"`)
	// Nobody but its own route shows it.
	for _, other := range []string{"/projects", "/projects/" + project.ID.String(), "/me/export", "/me/audit-log", "/projects/" + project.ID.String() + "/audit-log"} {
		rec := f.Do(t, http.MethodGet, other, token, "")
		if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "Acme Ltda") || strings.Contains(rec.Body.String(), "DE-35") {
			t.Errorf("%s: %d %s", other, rec.Code, rec.Body.String())
		}
	}

	audited := f.Scalar(t, `SELECT string_agg(a::text, ' ') FROM audit_log a`)
	if !strings.Contains(audited, string(models.AuditProjectLegalIdentitySet)) || !strings.Contains(audited, "cnpj") {
		t.Errorf("setting it isn't in the audit log")
	}
	for name, kept := range map[string]string{"audit log": audited, "logs": logs.String()} {
		for _, secret := range []string{"11144477735", exampleCPF, "77-35", "12ABC34501DE35", exampleCNPJ, "DE-35", "Ana Example", "Acme Ltda"} {
			if strings.Contains(kept, secret) {
				t.Errorf("%q is in the %s", secret, name)
			}
		}
	}

	rec = f.Do(t, http.MethodDelete, "/projects/"+project.ID.String(), token, "")
	if rec.Code != http.StatusNoContent || f.Scalar(t, `SELECT COUNT(*)::text FROM project_legal_identities`) != "0" {
		t.Errorf("deleting the project keeps who answered for it: %d", rec.Code)
	}
}
