package identityxtest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sync"
	"time"
	"uuid"

	"IdentityX/gen/client"
	"IdentityX/gen/db"
	"IdentityX/internal/testsetup"
	"IdentityX/models"
	"lib/crypto"
	"lib/testing/apitest"
)

// Seed puts in the database what a test starts from, with the queries of the
// app. What a test is about goes through the API.
//
// Each method makes something whole, as the app would leave it.
type Seed struct {
	suite *Suite
	// legalRequired is whether a project needs to say who answers for it.
	legalRequired bool
}

func (s Seed) db() *db.DB { return db.NewDB(s.suite.DB.Pool) }

func (s Seed) must(err error) {
	s.suite.Helper()
	if err != nil {
		s.suite.Fatalf("seed: %v", err)
	}
}

// Password is everybody's.
const Password = "S3curePassw0rd!"

// Hashing takes long, so everybody has the same hash.
var passwordHash = sync.OnceValues(func() (string, error) { return crypto.Hash(Password, crypto.Default) })

// Person has a verified account on the platform, and is signed in. Their email
// is name@example.com.
func (s Seed) Person(name string) *Person {
	s.suite.Helper()
	return s.person(name, nil)
}

// User is a Person of a project's own.
func (s Seed) User(name string, project models.Project) *Person {
	s.suite.Helper()
	return s.person(name, &project.ID)
}

// Users adds that many users to a project, for a test of how many it has. They
// have no password, and nobody is signed in.
func (s Seed) Users(project models.Project, count int) {
	s.suite.Helper()
	for range count {
		_, err := s.db().RegisterActor(s.suite.Context(), db.RegisterActorParams{
			Type: models.HumanActorType, AuthMethod: models.GoogleAuthMethod, ProjectID: &project.ID,
			Email: new(uuid.New().String() + "@example.com"), VerifiedAt: new(time.Now()),
		})
		s.must(err)
	}
}

func (s Seed) person(name string, project *uuid.UUID) *Person {
	s.suite.Helper()
	hash, err := passwordHash()
	s.must(err)
	actor, err := s.db().RegisterActor(s.suite.Context(), db.RegisterActorParams{
		Type: models.HumanActorType, AuthMethod: models.PasswordAuthMethod, ProjectID: project,
		Email: new(name + "@example.com"), PasswordHash: &hash, VerifiedAt: new(time.Now()),
	})
	s.must(err)
	who := &Person{ID: actor.ID, Name: name, suite: s.suite, project: project}
	tokens, problem := who.LogIn()
	s.suite.NoProblem(problem)
	who.Client = s.suite.SignedIn(tokens)
	return who
}

// SuperAdmin is a Person who runs the platform, and can do everything on it.
func (s Seed) SuperAdmin(name string) *Person {
	s.suite.Helper()
	return s.staff(name, models.PlatformRoleSuperAdmin)
}

// Admin is an admin of the platform who isn't a super admin.
func (s Seed) Admin(name string) *Person {
	s.suite.Helper()
	return s.staff(name, models.PlatformRoleAdmin)
}

// Support is a Person who helps on the platform, and only reads.
func (s Seed) Support(name string) *Person {
	s.suite.Helper()
	return s.staff(name, models.PlatformRoleSupport)
}

func (s Seed) staff(name string, role models.PlatformRole) *Person {
	s.suite.Helper()
	who := s.Person(name)
	_, err := s.db().GivePlatformRole(s.suite.Context(), db.GivePlatformRoleParams{ActorID: who.ID, Role: role})
	s.must(err)
	return who
}

// Org is a private organization, of an owner and the members it has.
func (s Seed) Org(slug string, owner *Person, members ...*Person) models.Organization {
	s.suite.Helper()
	return s.org(slug, models.ProfileVisibilityPrivate, owner, members)
}

// PublicOrg is an Org that anybody sees.
func (s Seed) PublicOrg(slug string, owner *Person, members ...*Person) models.Organization {
	s.suite.Helper()
	return s.org(slug, models.ProfileVisibilityPublic, owner, members)
}

func (s Seed) org(slug string, visibility models.ProfileVisibility, owner *Person, members []*Person) models.Organization {
	s.suite.Helper()
	org, err := s.db().CreateOrganization(s.suite.Context(), db.CreateOrganizationParams{
		OwnerID: &owner.ID, Name: slug, Slug: slug, Visibility: visibility,
	})
	s.must(err)
	s.member(org, owner, models.OrganizationRoleOwner)
	for _, member := range members {
		s.member(org, member, models.OrganizationRoleMember)
	}
	return *org
}

// OrgAdmin makes somebody an admin of an organization.
func (s Seed) OrgAdmin(org models.Organization, who *Person) {
	s.suite.Helper()
	s.member(&org, who, models.OrganizationRoleAdmin)
}

// OrgOwner makes somebody another owner of an organization.
func (s Seed) OrgOwner(org models.Organization, who *Person) {
	s.suite.Helper()
	s.member(&org, who, models.OrganizationRoleOwner)
}

func (s Seed) member(org *models.Organization, who *Person, role models.OrganizationRole) {
	s.suite.Helper()
	s.must(s.db().AddOrganizationMember(s.suite.Context(), db.AddOrganizationMemberParams{
		OrganizationID: org.ID, ActorID: who.ID, Role: role,
	}))
}

// Project is a project of somebody's own, and the members it has. The app makes
// it, because it also makes the keys that its users sign in with.
func (s Seed) Project(slug string, owner *Person, members ...*Person) models.Project {
	s.suite.Helper()
	return s.project(slug, owner, nil, members)
}

// OrgProject is a project of an organization, with members besides the
// organization's.
func (s Seed) OrgProject(slug string, owner *Person, org models.Organization, members ...*Person) models.Project {
	s.suite.Helper()
	return s.project(slug, owner, &org.ID, members)
}

func (s Seed) project(slug string, owner *Person, org *uuid.UUID, members []*Person) models.Project {
	s.suite.Helper()
	body := models.CreateProjectInput{Name: slug, BrandSlug: models.BrandSlug(slug), OrganizationID: org}
	if s.legalRequired {
		body.SupportEmail, body.AgreementVersion = new("help@example.com"), new("1.0")
		body.LegalName, body.TaxID = &owner.Name, new("111.444.777-35") // the made-up CPF of its documentation
	}
	project, problem := owner.CreateProject(body)
	s.suite.NoProblem(problem)
	for _, member := range members {
		s.projectMember(project, member, models.ProjectRoleMember)
	}
	return project
}

// ProjectAdmin makes somebody an admin of a project.
func (s Seed) ProjectAdmin(project models.Project, who *Person) {
	s.suite.Helper()
	s.projectMember(project, who, models.ProjectRoleAdmin)
}

// ProjectOwner makes somebody another owner of a project.
func (s Seed) ProjectOwner(project models.Project, who *Person) {
	s.suite.Helper()
	s.projectMember(project, who, models.ProjectRoleOwner)
}

func (s Seed) projectMember(project models.Project, who *Person, role models.ProjectRole) {
	s.suite.Helper()
	s.must(s.db().AddProjectMember(s.suite.Context(), db.AddProjectMemberParams{
		ProjectID: project.ID, ActorID: who.ID, Role: role, Metadata: json.RawMessage(`{}`),
	}))
}

// Server is the server of a project: it sends an API key.
func (s Seed) Server(project models.Project, owner *Person) *client.Client {
	s.suite.Helper()
	return client.New(s.suite.WithKey(s.APIKey(project, owner)))
}

// APIKey is a key of a new service of a project.
func (s Seed) APIKey(project models.Project, owner *Person) string {
	s.suite.Helper()
	service, err := s.db().RegisterActor(s.suite.Context(), db.RegisterActorParams{
		Type: models.ServiceActorType, AuthMethod: models.APIKeyAuthMethod, ProjectID: &project.ID,
	})
	s.must(err)
	path := "/projects/" + project.ID.String() + "/api_keys"
	body := apitest.Object{"subject_id": service.ID, "name": "server", "env": "live"}
	key, problem := owner.Call(http.MethodPost, path, body).Model[models.CreateAPIKeyResponse]()
	s.suite.NoProblem(problem)
	return key.RawKey
}

// UnverifiedDomain gives a project a domain that nobody proved yet.
func (s Seed) UnverifiedDomain(project models.Project, domain string) {
	s.suite.Helper()
	_, err := s.db().SetProjectDomain(s.suite.Context(), db.SetProjectDomainParams{
		ID: project.ID, Domain: &domain, DomainToken: new("token"),
	})
	s.must(err)
}

// VerifiedDomain gives a project a domain, without the DNS that proves it.
func (s Seed) VerifiedDomain(project models.Project, domain string) {
	s.suite.Helper()
	s.UnverifiedDomain(project, domain)
	_, err := s.db().MarkProjectDomainVerified(s.suite.Context(), db.MarkProjectDomainVerifiedParams{
		ID: project.ID, Domain: &domain, Now: new(time.Now()),
	})
	s.must(err)
}

// GoogleLogin lets the users of a project sign in with Google.
func (s Seed) GoogleLogin(project models.Project) {
	s.suite.Helper()
	secret, err := testsetup.Vault.EncryptPrivateKey([]byte("secret"))
	s.must(err)
	_, err = s.db().CreateProjectOAuthProvider(s.suite.Context(), db.CreateProjectOAuthProviderParams{
		ProjectID: project.ID, Provider: models.GoogleIdentityProvider, ClientID: project.Name,
		EncryptedClientSecret: secret, CallbackUrl: "https://app.test/callback",
	})
	s.must(err)
}

// Terms is a version of a project's terms, like 2.1, which takes effect in 30
// days. Its text is the version.
func (s Seed) Terms(project models.Project, version string) models.LegalDocument {
	s.suite.Helper()
	return s.legalDocument(models.LegalTerms, &project.ID, version)
}

// Agreement is a version of the project agreement, like Terms. The platform has
// 1.0 from the start.
func (s Seed) Agreement(version string) models.LegalDocument {
	s.suite.Helper()
	return s.legalDocument(models.LegalProjectAgreement, nil, version)
}

func (s Seed) legalDocument(kind models.LegalDocumentKind, project *uuid.UUID, version string) models.LegalDocument {
	s.suite.Helper()
	number, err := models.ParseLegalVersion(version)
	s.must(err)
	change := models.LegalMajor
	if number.Revision > 0 {
		change = models.LegalRevision
	}
	hash := sha256.Sum256([]byte(version))
	document, err := s.db().InsertLegalDocument(s.suite.Context(), db.InsertLegalDocumentParams{
		ProjectID: project, Kind: kind, Major: number.Major, Revision: number.Revision, Change: change,
		Summary: "Changed.", Content: version, ContentHash: hex.EncodeToString(hash[:]), EffectiveAt: time.Now().AddDate(0, 0, 30),
	})
	s.must(err)
	return *document
}

// BeforeTheAgreement makes a project older than the agreement. Only a migration
// did that, so no query of the app does.
func (s Seed) BeforeTheAgreement(project models.Project) {
	s.suite.Helper()
	s.suite.DB.Exec(s.suite, `UPDATE projects SET agreement_migrated_at = NOW() WHERE id = $1`, project.ID)
}

// BeforeTheUserLimit makes a project older than the limit of users, with the 60
// days that the migration gave to those.
func (s Seed) BeforeTheUserLimit(project models.Project) {
	s.suite.Helper()
	s.suite.DB.Exec(s.suite, `INSERT INTO project_verifications (project_id, grace_reason, grace_ends_at)
		VALUES ($1, 'existing_project', NOW() + INTERVAL '60 days')`, project.ID)
}

// Profile is an empty profile of somebody's. Its handle is their name.
func (s Seed) Profile(who *Person, visibility models.ProfileVisibility) {
	s.suite.Helper()
	_, err := s.db().UpsertActorProfile(s.suite.Context(), db.UpsertActorProfileParams{
		ActorID: &who.ID, Profile: json.RawMessage(`{}`), SchemaVersion: 1, Handle: &who.Name, Visibility: new(string(visibility)),
	})
	s.must(err)
}
