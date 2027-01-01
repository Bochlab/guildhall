// Package api holds the JSON types of the HTTP API. The UI's TypeScript types
// are generated from them with tygo.
package api

import (
	"encoding/json"
	"time"
)

//go:generate go tool tygo generate

type SetupStatus struct {
	Needed bool `json:"needed"`
	// SSO is true when OIDC is set, and the login shows its button.
	SSO bool `json:"sso"`
	// PlainHTTP is true when GUILDHALL_URL is http:// and not localhost: every page shows a warning banner.
	PlainHTTP bool `json:"plainHTTP"`
}

type SetupRequest struct {
	Token    string `json:"token"`
	Email    string `json:"email"`
	Password string `json:"password"`
	// Alone: whoever makes a release may publish it. Otherwise someone else approves each one first. Settings changes it.
	Alone bool `json:"alone"`
}

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type Me struct {
	// ID scopes browser preferences without storing an email address.
	ID    int64  `json:"id"`
	Email string `json:"email"`
	// Name is how the person asks to be shown; empty for the part of their email before the @.
	Name string `json:"name"`
	// Roles are the roles the person has, of learner, instructor, author, trainer, owner and admin. Everyone is a learner,
	// and an Admin has all: owner once there is an Organization, and trainer once there is a Work Role.
	Roles []string `json:"roles"`
	// ViewAs is the one of Roles they work in now, and empty for all their rights together. IsAdmin, IsInstructor, IsAuthor
	// and Sites say what holds in it.
	ViewAs  string `json:"viewAs"`
	IsAdmin bool   `json:"isAdmin"`
	// IsInstructor is the all-content Instructor role.
	IsInstructor bool `json:"isInstructor"`
	// IsAuthor: works in the Forge.
	IsAuthor bool `json:"isAuthor"`
	// Avatar is the avatar the person picked, a name under the UI's art/avatars; empty until they pick one.
	Avatar string `json:"avatar"`
	// XP is what the person earned; their Level is computed from it.
	XP int `json:"xp"`
	// Sites are the sites the person may enter, of learn, arena, teach, org, forge and admin; none for a Launched login.
	Sites []string `json:"sites"`
	// Launched is true for a login another LMS's launch opened: it reaches one Range Unit.
	Launched bool `json:"launched,omitempty"`
	// LudusKey: the person may have the key of their own Ludus user.
	LudusKey bool `json:"ludusKey,omitempty"`
}

// ViewAs has this login work in one of the person's roles (POST /api/view-as), empty for all; the answer is Me.
type ViewAs struct {
	Role string `json:"role"`
}

// AvatarRequest picks the person's own avatar; empty goes back to the default.
type AvatarRequest struct {
	Avatar string `json:"avatar"`
}

// NameRequest sets how a person is shown; empty goes back to their email.
type NameRequest struct {
	Name string `json:"name"`
}

// Named is the name a person chose, for a page that has their email.
type Named struct {
	Email string `json:"email"`
	Name  string `json:"name"`
}

// LudusKey is a staff member's own Ludus user key, shown once and never kept by Guildhall.
type LudusKey struct {
	URL    string `json:"url"` // LUDUS_URL
	UserID string `json:"userID"`
	APIKey string `json:"apiKey"`
}

type Error struct {
	Error string `json:"error"`
	// Code names a refusal the UI acts on: ambiguous_template asks an Admin to confirm which version a template on Ludus
	// is (InstallRequest.Adopt); au_closed says an activity's launch is closed or replaced, so the page opens it again;
	// busy says that a write did not get its turn, so nothing of it was kept and it may be sent again;
	// submit_waits asks a Range's owner whether an Exam's Submit may count as used (DestroyRequest.UseSubmit).
	// moved says that someone saved since the revision a change was made from: Moved names each project an upload would run over.
	Code  string  `json:"code,omitempty"`
	Moved []Moved `json:"moved,omitempty"`
}

// Moved is a project, named by its folder, whose newest revision is not the one an upload was made from.
type Moved struct {
	Project  string `json:"project"`
	Revision int32  `json:"revision"`
	By       string `json:"by"`
}

// Status is how Ludus is and what is left of the limits. Empty values mean unknown.
type Status struct {
	LudusVersion string `json:"ludusVersion"`
	// LudusProblem is why Guildhall may not call Ludus until an Admin acts, such as before setup; empty otherwise.
	// Only an Admin reads what is wrong with it.
	LudusProblem string `json:"ludusProblem"`
	Usage        Usage  `json:"usage"`
}

// Waiting is how much waits for a person on the sites where they do something for others, counted only where they may
// enter.
type Waiting struct {
	Teach int `json:"teach"` // Exams to sign off
	Forge int `json:"forge"` // releases to review, and their own sent back or not live yet
	Org   int `json:"org"`   // people who ask for a Work Role, and Simulations of one that nobody is left to run
	// Simulations are those, of every kind, for an Admin.
	Simulations int `json:"simulations"`
}

// TeachHome is what Teach's first page shows: the Exams that wait longest for a sign-off, and the Assignments that are
// open or about to open, have someone past due, or give an older release than the newest. Each list is short, with how
// many there are in all.
type TeachHome struct {
	Reviews      []Review    `json:"reviews"`
	ReviewsAll   int         `json:"reviewsAll"`
	Running      []TeachItem `json:"running"`
	RunningAll   int         `json:"runningAll"`
	Late         []TeachItem `json:"late"`
	LateAll      int         `json:"lateAll"`
	NewerRelease []TeachItem `json:"newerRelease"`
	NewerAll     int         `json:"newerAll"`
	Today        string      `json:"today"`
}

// TeachItem is an Assignment with its people counted.
type TeachItem struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Style    string `json:"style"`
	Title    string `json:"title"`
	To       string `json:"to"`
	OpensOn  string `json:"opensOn"`
	ClosesOn string `json:"closesOn"`
	DueOn    string `json:"dueOn"`
	People   int    `json:"people"`
	Done     int    `json:"done"`
	PastDue  int    `json:"pastDue"`
	// Version is the Course release it gives, and Newer the newest one when that is another.
	Version int32 `json:"version,omitempty"`
	Newer   int32 `json:"newer,omitempty"`
}

// Usage is the server's RAM in use out of the Server Budget, the person's Ranges out of their Range Limit,
// and whether a Range may be extended.
type Usage struct {
	RAMUsedGB float64 `json:"ramUsedGB"`
	// ServerBudgetGB is 0 until an Admin sets it.
	ServerBudgetGB int  `json:"serverBudgetGB"`
	RangesUsed     int  `json:"rangesUsed"`
	RangeLimit     int  `json:"rangeLimit"`
	RangeExtension bool `json:"rangeExtension"`
	// RangeLifetimeHours is how long a new Range lives; 0 while Range Lifetime is off.
	RangeLifetimeHours int `json:"rangeLifetimeHours"`
	// OutsideTracked: Ranges made outside Guildhall are shown (Settings.TrackOutsideRanges).
	OutsideTracked bool `json:"outsideTracked"`
}

// Settings are the limits an Admin sets.
type Settings struct {
	// RangeLimit is how many Ranges each person may hold.
	RangeLimit int `json:"rangeLimit"`
	// ServerBudgetGB is the RAM all Ranges together may use; 0 until set, and no launch is possible until then.
	ServerBudgetGB int `json:"serverBudgetGB"`
	// MaxDeploys is how many Ranges start at once; later launches wait in the Launch Queue.
	MaxDeploys int `json:"maxDeploys"`
	// RangeLifetimeHours is how long a new Range lives, and how much each extension adds.
	RangeLifetimeHours int `json:"rangeLifetimeHours"`
	// RangeExtension lets an owner extend a Range, and again whenever it is in its last hour; off, no Range is extended.
	RangeExtension bool `json:"rangeExtension"`
	// Each limit applies only while its switch is on; off, its number is kept for later.
	RangeLimitOn    bool `json:"rangeLimitOn"`
	ServerBudgetOn  bool `json:"serverBudgetOn"`
	MaxDeploysOn    bool `json:"maxDeploysOn"`
	RangeLifetimeOn bool `json:"rangeLifetimeOn"`
	// TrackOutsideRanges reads the Ranges made outside Guildhall from Ludus at each sweep, to show them read-only and
	// count their RAM. Off, Guildhall asks Ludus nothing about them and counts only its own Ranges.
	TrackOutsideRanges bool `json:"trackOutsideRanges"`
	// SecondPerson: a release needs the approval of someone who did not make it. A change without it leaves it as it is.
	SecondPerson *bool `json:"secondPerson,omitempty"`
	// ForgeLimitGB is what the Forge may keep: past it a save, an upload, a pull and a new release are refused. A change
	// without its switch leaves both as they are.
	ForgeLimitGB int   `json:"forgeLimitGB"`
	ForgeLimitOn *bool `json:"forgeLimitOn,omitempty"`
	// InstructorKeys: an Instructor may have the key of their own Ludus user, as an Admin always may. Turned off, the keys
	// Instructors hold end. A change without it leaves it as it is.
	InstructorKeys *bool `json:"instructorKeys,omitempty"`
	// WatchersShown: the participants of a Simulation are shown who watches their screen. It is only read here, and changed
	// with a WatchersRequest.
	WatchersShown bool `json:"watchersShown"`
}

// WatchersRequest says whether participants are shown who watches their screen. Whoever takes control or connects to a
// Workstation is always shown.
type WatchersRequest struct {
	Shown bool `json:"shown"`
}

// RecordStore is what of the record store reaches outside Guildhall: who may read it, and the copy to another one.
type RecordStore struct {
	// Endpoint is the xAPI address the readers use.
	Endpoint string      `json:"endpoint"`
	Readers  []LRSReader `json:"readers"`
	Copy     LRSCopy     `json:"copy"`
}

// LRSReader is a read-only credential of one system: the statements of Course (a slug), or of all when it is empty.
type LRSReader struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Course string `json:"course"`
	Key    string `json:"key"`
	// Secret is there only in the answer that makes the reader.
	Secret string     `json:"secret,omitempty"`
	Used   *time.Time `json:"used,omitempty"`
}

// LRSCopy is the other record store every statement is also sent to, while Enabled. The rest is how it goes.
type LRSCopy struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url"`
	Key     string `json:"key"`
	// Secret is only ever sent to Guildhall; empty keeps the one there. HasSecret is whether there is one.
	Secret    string     `json:"secret,omitempty"`
	HasSecret bool       `json:"hasSecret"`
	Waiting   int        `json:"waiting"`
	Refused   int        `json:"refused"`
	Problem   string     `json:"problem"`
	Sent      *time.Time `json:"sent,omitempty"`
	// KeepWaiting is only ever sent to Guildhall: with a changed URL, what waits goes to the new address; else it is dropped.
	KeepWaiting bool `json:"keepWaiting,omitempty"`
}

// LudusLink is the Admin page Ludus. The admin key itself is never sent.
type LudusLink struct {
	URL        string `json:"url"`
	KeyPresent bool   `json:"keyPresent"`
	Version    string `json:"version"`
	Tier       string `json:"tier"`
	// URLFromEnv, KeyFromEnv and EndpointFromEnv: the environment sets it, which wins over what the page holds.
	URLFromEnv      bool `json:"urlFromEnv"`
	KeyFromEnv      bool `json:"keyFromEnv"`
	EndpointFromEnv bool `json:"endpointFromEnv"`
	// Endpoint is the WireGuard host:port used in place of the one Ludus names; empty uses that one.
	Endpoint string `json:"endpoint"`
	// TrustMode is confirmed, ca-file, or fingerprint.
	TrustMode   string `json:"trustMode"`
	Fingerprint string `json:"fingerprint"`
	// NewFingerprint is set when calls are stopped until an Admin trusts it: the certificate changed, or none was
	// confirmed yet (Fingerprint is empty).
	NewFingerprint string `json:"newFingerprint"`
	// OtherServer: this is another Ludus server than the one Guildhall's Ranges are on, so it is not called.
	OtherServer bool          `json:"otherServer"`
	Checks      []HealthCheck `json:"checks"`
}

// HealthCheck is one line of a health checklist.
type HealthCheck struct {
	Name string `json:"name"`
	// State is ok, warn, or fail.
	State string `json:"state"`
	// Value is a short reading for the right of the row, such as a version or "up".
	Value  string `json:"value"`
	Detail string `json:"detail"`
}

// LudusLookRequest asks which server is at a URL, before a key goes to it.
type LudusLookRequest struct {
	URL string `json:"url"`
}

// LudusSeen is the server found there and its certificate.
type LudusSeen struct {
	URL         string    `json:"url"`
	Fingerprint string    `json:"fingerprint"`
	Issuer      string    `json:"issuer"`
	Names       []string  `json:"names"`
	Expires     time.Time `json:"expires"`
	// Public: a public CA vouches for the certificate.
	Public bool `json:"public"`
	// Known: it is the one already confirmed for this URL.
	Known bool `json:"known"`
}

// LudusConnectRequest takes up a Ludus server. Fingerprint is the one the Admin confirmed; the key goes to no other.
type LudusConnectRequest struct {
	URL         string `json:"url"`
	APIKey      string `json:"apiKey"`
	Fingerprint string `json:"fingerprint"`
	// OldServerGone is what an Admin typed to give up the server Guildhall's Ranges are on: "the old server is gone".
	// Empty refuses another server than that one with LudusOther.
	OldServerGone string `json:"oldServerGone"`
	// Anyway gives it up although a Ludus server still answers at its address.
	Anyway bool `json:"anyway"`
}

// LudusOther refuses (409) a Ludus server that is not the one Guildhall's Ranges are on, with what giving that one up takes.
type LudusOther struct {
	Error string `json:"error"`
	Code  string `json:"code"` // other_server
	// OldURL is where the old server was last found. Answers: a Ludus server still answers there. Here: the one being
	// connected does. Neither: none answered just now.
	OldURL  string `json:"oldURL"`
	Answers bool   `json:"answers"`
	Here    bool   `json:"here"`
	// Ranges are Guildhall's on the old server, and Attempts the Submits on them that wait for a grade.
	Ranges   int64 `json:"ranges"`
	Attempts int64 `json:"attempts"`
}

type LudusEndpointRequest struct {
	Endpoint string `json:"endpoint"`
}

type TrustRequest struct {
	Fingerprint string `json:"fingerprint"`
}

// Blueprint is one Blueprint version, with what its card and review drawer show.
type Blueprint struct {
	ID          int64    `json:"id"`
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Version     string   `json:"version"`
	Tags        []string `json:"tags"`
	// Status is candidate, approved, retired (by staff, who may bring it back), or replaced by a newer release. Lists
	// show one entry per slug; the other versions are its history.
	Status string `json:"status"`
	// WasLive: people got it once, or do now.
	WasLive bool `json:"wasLive"`
	// ProjectID is its project in the Forge, on the lists of Teach and the Forge.
	ProjectID int64 `json:"projectId,omitempty"`
	// Rank is E, D, C, B, A, S, or S+, set on Approval; empty for a Candidate.
	Rank string `json:"rank"`
	// TestDeploy is the latest test deploy of this version: a launch of it while a Candidate.
	TestDeploy TestDeploy `json:"testDeploy"`
	// Banner is true when the version brought its own banner.png, served at /api/blueprints/{id}/banner.
	Banner bool `json:"banner"`
	// SubmittedBy is the email of who submitted it to review.
	SubmittedBy string `json:"submittedBy"`
	// SubmittedAt is when Guildhall recorded this version.
	SubmittedAt  time.Time    `json:"submittedAt"`
	VMs          []VM         `json:"vms"`
	CPUs         int          `json:"cpus"`
	RAMGB        float64      `json:"ramGB"`
	Network      Network      `json:"network"`
	Workstation  *Workstation `json:"workstation"` // nil: no Workstation, WireGuard only
	Dependencies []Dependency `json:"dependencies"`
	RangeConfig  string       `json:"rangeConfig"`
	// Blocks says what stops a Candidate's Approval; Warnings what the approver should know. Empty unless a Candidate.
	Blocks   []string `json:"blocks"`
	Warnings []string `json:"warnings"`
	// Unverified lists a Candidate's Dependencies no passing test deploy has used; empty unless a Candidate.
	Unverified []Unverified `json:"unverified"`
	// Public is the Blueprint's Visibility, the same for every version: Public, everyone may launch it; Private, only
	// staff and those it is assigned to.
	Public bool `json:"public"`
	// UsualSeconds is how long its launches usually take; absent before the first one ended.
	UsualSeconds int `json:"usualSeconds,omitempty"`
	// Blocked says why the person may not launch it now, such as an Assignment not open yet; only on the Ranges page.
	Blocked string `json:"blocked,omitempty"`
}

// TestDeploy is the latest test deploy of a Blueprint version, an optional check before Approval.
type TestDeploy struct {
	// State is none, running, passed, or failed.
	State string `json:"state"`
	// At is when it was launched; nil when none.
	At *time.Time `json:"at"`
	// Error says why it failed.
	Error string `json:"error"`
}

// Unverified is a Dependency of a Candidate that no passing test deploy has used, and why.
type Unverified struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Version string `json:"version"`
	// Reason is why it is unverified: not installed on the Ludus server yet, or no passing test deploy used it.
	Reason string `json:"reason"`
}

// Visibility sets a Course's or Blueprint's Visibility.
type Visibility struct {
	Public bool `json:"public"`
}

// VM is one VM of a Blueprint, the router included.
type VM struct {
	Name        string  `json:"name"`
	Hostname    string  `json:"hostname"`
	Template    string  `json:"template"`
	VLAN        int     `json:"vlan"`
	IPLastOctet int     `json:"ipLastOctet"`
	RAMGB       float64 `json:"ramGB"`
	CPUs        int     `json:"cpus"`
	Router      bool    `json:"router"`
	Workstation bool    `json:"workstation"`
	// Windows: the grader reaches it over WinRM, not SSH.
	Windows bool `json:"windows,omitempty"`
	// Domain is the Windows domain it belongs to, and DomainRole what it is there: primary-dc, alt-dc or member.
	Domain     string `json:"domain,omitempty"`
	DomainRole string `json:"domainRole,omitempty"`
	// Controls is the domain it is a domain controller of, in lower case.
	Controls string `json:"-"`
	// IP and PoweredOn are a Range's VM as Ludus reports it now; a Blueprint's VMs have neither.
	IP        string `json:"ip,omitempty"`
	PoweredOn bool   `json:"poweredOn,omitempty"`
	// Reported distinguishes a stopped VM from one missing from the Simulation inspection.
	Reported bool `json:"reported,omitempty"`
}

type Network struct {
	InterVLANDefault string `json:"interVlanDefault"`
	// ExternalDefault and WireGuardDefault say whether the VMs reach the internet, and those who are on the Range's VPN.
	ExternalDefault  string        `json:"externalDefault"`
	WireGuardDefault string        `json:"wireguardDefault"`
	Rules            []NetworkRule `json:"rules"`
	// Blocked are the networks outside that no VM reaches, whatever the rules say.
	Blocked []string `json:"blocked"`
}

type NetworkRule struct {
	Name    string `json:"name"`
	VLANSrc string `json:"vlanSrc"`
	VLANDst string `json:"vlanDst"`
	// HostSrc and HostDst are the last number of the one address it is about, or a few as 10-20; empty for all of the VLAN.
	HostSrc  string `json:"hostSrc,omitempty"`
	HostDst  string `json:"hostDst,omitempty"`
	Protocol string `json:"protocol"`
	Ports    string `json:"ports"`
	Action   string `json:"action"`
}

// LudusTemplate is a template of the Ludus server that a Range design may name.
type LudusTemplate struct {
	Name    string `json:"name"`
	Built   bool   `json:"built"`
	Windows bool   `json:"windows"`
}

// Workstation is the Blueprint's Workstation definition: the VM, and the
// templates a Trainee may pick for it, default preselected.
type Workstation struct {
	VM      string   `json:"vm"`
	Default string   `json:"default"`
	Allowed []string `json:"allowed"`
}

// InstallRequest is what the Admin reviewed before Install on Ludus: the installed version it replaces and the
// Approved Blueprints it affects. Both optional; when given, Install refuses (409) if either changed.
type InstallRequest struct {
	Replacing int64    `json:"replacing"`
	Affects   []string `json:"affects"`
	// Adopt is an Admin's confirmation that the template Ludus holds under the name of an uncertain folder template
	// (Dependency.Unsure) is this version.
	Adopt bool `json:"adopt"`
	// AffectsIDs are the IDs of the Approved Blueprint versions behind Affects (Dependency.AffectsIDs).
	AffectsIDs []int64 `json:"affectsIds"`
	// Restore is the Admin's confirmation of Restore on Ludus (Dependency.Restores). Install of a version to restore
	// refuses (409) without it, and one sent for a version no longer to restore is refused too.
	Restore bool `json:"restore"`
}

// Dependency is a role, collection, or template a Blueprint needs.
type Dependency struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Version is the pinned galaxy version, a folder role's content digest, or empty.
	Version string `json:"version"`
	// Origin is folder (a role or template of a project), galaxy, ludus (a template built into the Ludus server), or Guildhall (its own grader role).
	Origin string `json:"origin"`
	// Status is candidate, approved, or replaced (approved, but Guildhall has since installed another version of this name).
	// Approval installs nothing: an Admin installs an approved version on Ludus.
	Status     string     `json:"status"`
	ApprovedAt *time.Time `json:"approvedAt"`
	// Installed is true for the version Guildhall installed on the Ludus server and has not replaced since, and for a
	// template built into the Ludus server. An Approved Blueprint launches only once its Dependencies are installed.
	Installed   bool       `json:"installed"`
	InstalledAt *time.Time `json:"installedAt"`
	// Unsure is true for a folder template an install that was cut off may have deleted: not installed, and
	// Install takes a copy of its name on Ludus as this version only when the Admin confirms it (InstallRequest.Adopt).
	Unsure bool `json:"unsure"`
	// TestOnly says so, and what comes after it, of a role or collection Ludus holds for a test run only.
	TestOnly string `json:"testOnly"`
	// Historical is true for a version a later install superseded: replaced, or older than a version of its name that
	// has been installed. It has no Install action: Install refuses it (409, historical_dependency), as it would roll
	// back the shared copy. A historical Candidate can still be approved, which records it replaced.
	Historical bool `json:"historical"`
	// Restores is true for the folder template Ludus deleted last to make room for another version whose install then
	// failed, while no version of its name is installed: Install puts back that exact copy.
	Restores bool `json:"restores"`
	// Recovery is, for a template version that is history or to restore while Ludus holds no copy of its name Guildhall
	// installed, what brings one back, for the review warnings; the server's only.
	Recovery string `json:"-"`
	// SharedVersion is, for a historical role or collection, the version of its name Guildhall has installed, which its
	// Ranges run; empty when none is. SharedPinned says Ludus can report that version (a pinned galaxy one). The
	// server's only, for the review warnings.
	SharedVersion string `json:"-"`
	SharedPinned  bool   `json:"-"`
	// Drift compares an installed role or collection with what Ludus reports now: empty when they agree or for a
	// template, missing when Ludus no longer lists it, differs when Ludus reports another version (LudusVersion), and
	// unknown when Ludus reports no version, as for a role uploaded from a folder. Empty too when Ludus did not answer.
	Drift        string `json:"drift"`
	LudusVersion string `json:"ludusVersion"`
	// Managed is true for Guildhall's own grader role, which Guildhall installs itself at the launch that needs it, again
	// when Ludus no longer holds it; it has no Install action.
	Managed bool `json:"managed"`
	// Replacing is the ID of the version of this name Guildhall has installed, which installing this one replaces; 0
	// when none is, or this is it. Install takes it back with the reviewed affects, and refuses if either changed.
	Replacing int64 `json:"replacing"`
	// Build is a template's Ludus build state: built, building, or not built; empty when unknown or not a template.
	Build string `json:"build"`
	// UsedBy are the Blueprint versions, Candidate or Approved, that need this version. Only on the Admin page Roles and templates.
	UsedBy []BlueprintRef `json:"usedBy"`
	// SubmittedAt is when Guildhall first recorded this version; SubmittedBy who submitted the first Blueprint version that
	// brought it, empty for Guildhall's own.
	SubmittedAt time.Time `json:"submittedAt"`
	SubmittedBy string    `json:"submittedBy"`
	// Affects names the Approved Blueprints whose installed copy of this role, collection, or folder template installing
	// this version replaces.
	Affects []string `json:"affects"`
	// AffectsIDs are the IDs of those Blueprint versions: two versions can share a name and version label.
	AffectsIDs []int64 `json:"affectsIds"`
	// OnServer is true for a folder role not installed by Guildhall whose name a global role on the Ludus server already has.
	OnServer bool `json:"onServer"`
}

// BlueprintRef names one Blueprint version; a list groups them by Slug, which a rename keeps.
type BlueprintRef struct {
	ID      int64  `json:"id"`
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Version string `json:"version"`
	Status  string `json:"status"`
}

// DependencyFiles is one folder role or template a Blueprint version uses, every file as stored at Submit,
// and for a Candidate the same one in the last approved version, for the review drawer's diff.
type DependencyFiles struct {
	// Kind is role or template.
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Version is the content digest; empty when only the last approved version used it.
	Version string        `json:"version"`
	Files   []ContentFile `json:"files"`
}

// ContentFile is one file of a role or template of a project, by its path inside it.
type ContentFile struct {
	Path string `json:"path"`
	// Text is the file's content; empty for a binary file.
	Text   string `json:"text"`
	Binary bool   `json:"binary"`
	Size   int    `json:"size"`
	// Digest is a hash of the content, so a diff can tell whether a binary file changed.
	Digest string `json:"digest"`
}

// CoursePackage is what a Course version froze at Submit, for staff review: inert JSON, never the ZIPs, which are
// downloads of their own.
type CoursePackage struct {
	CourseID      int64  `json:"courseId"`
	Source        string `json:"source"`
	BuildRevision string `json:"buildRevision"`
	Fingerprint   string `json:"fingerprint"`
	// ZipSHA256 and ZipSize are the effective ZIP's, at /api/courses/{id}/package/effective.
	ZipSHA256 string `json:"zipSha256"`
	ZipSize   int    `json:"zipSize"`
	// Original is an imported Course's cmi5.zip as delivered, at /api/courses/{id}/package/original; nil otherwise.
	Original *FileDigest `json:"original"`
	// Manifest is the package manifest: the AU binding, file checksums, provenance.
	Manifest json.RawMessage `json:"manifest"`
	// Outline is the composed outline the effective cmi5.xml carries, in document order.
	Outline []OutlineItem `json:"outline"`
	// Exports says that the version has a package for another LMS, at /api/courses/{id}/export.
	Exports bool `json:"exports"`
}

// CourseReach is who an Approval or a retirement of a Course version reaches. Assignments name the
// Course; Assigned is the people they reach now, whom a release does not move by itself. Worked is the people who made an
// Attempt at this version or launched one of its AUs. Campaigns are the Campaigns that hold the Course,
// and Unfinished the distinct current members of them with no completion receipt yet.
type CourseReach struct {
	Assignments int             `json:"assignments"`
	Assigned    int             `json:"assigned"`
	Worked      int             `json:"worked"`
	Campaigns   []ReachCampaign `json:"campaigns"`
	Unfinished  int             `json:"unfinished"`
}

// ReachCampaign is a Campaign that holds a Course, as its Approval or retirement would change it: the Course
// is its step Position; Unfinished is how many current members have no completion receipt of it, who resume at that
// step if it changes. Gap says, when set, that this Approval or retirement leaves the step with no live release of the
// Course, so only who started it can finish the Campaign; receipts already kept stay.
type ReachCampaign struct {
	ID         int64  `json:"id"`
	Title      string `json:"title"`
	Position   int    `json:"position"`
	Unfinished int    `json:"unfinished"`
	Gap        string `json:"gap,omitempty"`
}

// OutlineItem is one block or AU of a version's composed outline, read from its frozen cmi5.xml as text. Kind is block,
// or the AU's kind in the manifest (publisher, page, knowledge_check, quiz or range); Depth counts the blocks it is in.
// For an AU, AU is its index, MoveOn the rule as written and EffectiveMoveOn the one the package carries.
type OutlineItem struct {
	Depth           int      `json:"depth"`
	Kind            string   `json:"kind"`
	ID              string   `json:"id"`
	Title           string   `json:"title"`
	AU              *int     `json:"au,omitempty"`
	MoveOn          string   `json:"moveOn,omitempty"`
	EffectiveMoveOn string   `json:"effectiveMoveOn,omitempty"`
	MasteryScore    *float64 `json:"masteryScore,omitempty"`
}

// FileDigest is a file by its SHA-256 and size.
type FileDigest struct {
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
}

// Course is one Course version, for staff: it holds every expected answer and command.
type Course struct {
	ID          int64  `json:"id"`
	Slug        string `json:"slug"`
	Version     int32  `json:"version"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Style is course or ctf.
	Style string `json:"style"`
	// Status and WasLive are as a Blueprint's.
	Status      string       `json:"status"`
	WasLive     bool         `json:"wasLive"`
	ProjectID   int64        `json:"projectId,omitempty"`
	SubmittedBy string       `json:"submittedBy"`
	SubmittedAt time.Time    `json:"submittedAt"`
	Units       []CourseUnit `json:"units"`
	// Public is the Course's Visibility, the same for every version: Public, everyone may take it; Private, only staff
	// and those it is assigned to.
	Public bool `json:"public"`
	// Scoreboard is the Scoreboard switch, the same for every version; only a CTF may have it on.
	Scoreboard bool `json:"scoreboard"`
	// Blocks says what stops approving a Candidate; Warnings what approving it changes. Empty for other versions.
	Blocks   []string `json:"blocks"`
	Warnings []string `json:"warnings"`
	// Objectives are what a Trainee learns, as course.yml lists them.
	Objectives []string `json:"objectives"`
	// Source is folder for a course.yml Course, import for a cmi5.zip.
	Source string `json:"source"`
	// Activities is how many publisher's AUs the version's frozen package holds: an imported Course's activities, which
	// Units does not list.
	Activities int `json:"activities,omitempty"`
}

// CourseNotebook is a person's private draft on one Course release.
type CourseNotebook struct {
	Viewer   int64  `json:"viewer"`   // the signed-in person, echoed on save to detect a changed login
	Version  int64  `json:"version"`  // the Course version's ID
	Revision int64  `json:"revision"` // zero before the first save
	Notes    string `json:"notes"`
	Report   string `json:"report"`
}

// LearnCourse is a Course as a person taking it sees it: its latest Approved version, without what grades it.
type LearnCourse struct {
	// ID is the version shown; its images are at /api/courses/{id}/files/{path}.
	ID          int64  `json:"id"`
	Slug        string `json:"slug"`
	Version     int32  `json:"version"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// Style is course or ctf.
	Style  string `json:"style"`
	Public bool   `json:"public"`
	// Retired is true once staff retired the Course: nobody may start it.
	Retired bool `json:"retired"`
	// XP is what every Range Unit earned or earns: by the Rank of the version launched when passed, else by the
	// Ranks of their Blueprints' Approved versions.
	XP    int         `json:"xp"`
	Units []LearnUnit `json:"units"`
	// Objectives are what the Course teaches; Minutes is the sum of its Range Units' estimates, 0 when none has one.
	Objectives []string `json:"objectives"`
	Minutes    int      `json:"minutes"`
	// Banner is true when the version brought its own banner.png, served at /api/courses/{id}/files/banner.png.
	Banner bool `json:"banner"`
	// Tags give the Course card a category independently of the Range Units.
	Tags []string `json:"tags,omitempty"`
	// Scoreboard is true for a CTF whose Scoreboard is switched on: its Assignments' Scoreboards are at
	// /api/learn/courses/{slug}/scoreboards.
	Scoreboard bool `json:"scoreboard"`
	// PassedAt is when the person passed the Course, as Progress says.
	PassedAt *time.Time `json:"passedAt,omitempty"`
	// Progress is the person's standing in the Course, the same as every other read shows it.
	Progress *CourseStanding `json:"progress,omitempty"`
	// State says whether the person may take the Course today: open, scheduled when an Assignment of theirs opens later, or
	// finished once the last one closed. OpensOn is the day a scheduled one opens; ClosesOn the last day of a finished one,
	// and of an open one that ends. All empty for an Exam, which has Exam.
	State    string `json:"state,omitempty"`
	OpensOn  string `json:"opensOn,omitempty"`
	ClosesOn string `json:"closesOn,omitempty"`
	// Exam is the person's own sitting of an Exam; absent for other styles and for staff, who see an Exam whole.
	// Outside its days the Course carries only its title, style, and this.
	Exam *ExamTake `json:"exam,omitempty"`
	// Signed is what an Instructor decided on the Exam staff sat themselves, whom Exam tells nothing. Only on one Course.
	Signed *SignOff `json:"signed,omitempty"`
	// Next is the unit Continue offers in this Course, as Home picks it: the first counted unit still
	// outstanding that can be launched today, from the one last worked on; absent when none can be. Only on one Course.
	Next *Continue `json:"next,omitempty"`
	// Campaigns are those of the person that open the Course to them. Only on one Course.
	Campaigns []CourseCampaign `json:"campaigns,omitempty"`
}

// CourseCampaign is a Campaign of the person asking, as a Course in it names it: the Course is number Position of Courses.
type CourseCampaign struct {
	ID       int64  `json:"id"`
	Title    string `json:"title"`
	Position int    `json:"position"`
	Courses  int    `json:"courses"`
}

// ExamTake is a Trainee's sitting of an Exam, through the Assignment that gives it to them.
type ExamTake struct {
	AssignmentID int64 `json:"assignmentId"`
	// OpensOn and ClosesOn are the Assignment's days, YYYY-MM-DD.
	OpensOn  string `json:"opensOn"`
	ClosesOn string `json:"closesOn"`
	// ClosesAt is when the close day ends where Guildhall runs; absent without one.
	ClosesAt *time.Time `json:"closesAt,omitempty"`
	// State is scheduled before the open day, open, or review: waiting for review once every Range Unit used its
	// Submits, an Instructor ended it, or the close day passed. It is passed or failed once an Instructor signed it off.
	State string `json:"state"`
	// Note is what the Instructor wrote at sign-off, if anything.
	Note string `json:"note,omitempty"`
	// Blocked says why nothing can be launched or submitted now; empty while open.
	Blocked string `json:"blocked,omitempty"`
}

// LearnUnit is one unit of a LearnCourse, by its Kind.
type LearnUnit struct {
	// RangeAU is a Range Unit's AU in the Course's package: its Submit is an action on a launch of it.
	RangeAU *int `json:"rangeAU,omitempty"`
	// Satisfied is whether the unit counts as satisfied in the person's Progress; absent for a unit whose moveOn does
	// not count (NotApplicable).
	Satisfied *bool `json:"satisfied,omitempty"`
	// Started is true once the person worked on the unit in the version and sitting shown: launched it in the Course
	// player and was answered, launched its Range, or submitted it (WorkedOn). Only on one Course.
	Started bool `json:"started,omitempty"`
	// Kind tells a page from a Range Unit (range); a knowledge check or quiz is listed by its title alone.
	// publisher is a publisher's AU of an imported Course, whose Key is its AU id and which plays in a window of its
	// own on the publisher site. Every unit has a Key, so a Key alone never means a Range Unit.
	Kind string `json:"kind"`
	// Block is the titles of the blocks a publisher's AU sits in, outermost first, joined by " / "; empty at the root.
	// BlockID is those blocks' IDs, joined by spaces: two blocks of one title are two blocks.
	Block   string `json:"block,omitempty"`
	BlockID string `json:"blockId,omitempty"`
	// AU is the unit's index in its version's package, which the Course page launches: a publisher's AU, on the list
	// and on one Course; a page to complete, a knowledge check or a quiz on one Course, and on the list when it counts.
	AU *int `json:"au,omitempty"`
	// MoveOn is what satisfies the unit.
	MoveOn string `json:"moveOn,omitempty"`
	Page   string `json:"page,omitempty"`
	Key    string `json:"key,omitempty"`
	Title  string `json:"title"`
	// Instructions is the Range Unit's instructions file, which its images are relative to.
	Instructions string `json:"instructions,omitempty"`
	// Summary and Minutes are the Range Unit's own, from course.yml; PassMark is the share of points that passes.
	Summary  string  `json:"summary,omitempty"`
	Minutes  int     `json:"minutes,omitempty"`
	PassMark float64 `json:"passMark,omitempty"`
	// Text is the page's Markdown, or the Range Unit's instructions; only on one Course, not the list.
	Text string `json:"text,omitempty"`
	// Blueprint is the Approved version the Range Unit launches; nil once that Blueprint is retired.
	Blueprint *Blueprint `json:"blueprint,omitempty"`
	// XP is what passing the Range Unit earns, or once passed what it earned.
	XP int `json:"xp,omitempty"`
	// Blocked says why the unit cannot be launched today: a Range Unit, or an AU; empty when
	// it can.
	Blocked string `json:"blocked,omitempty"`
	// Range is the person's own Range of this Range Unit; only on one Course, not the list.
	Range *Range `json:"range,omitempty"`
	// PassedAt is when the person satisfied the Range Unit on the version shown (a pass, a prior credit or a signed
	// Exam): a new version starts fresh. XP is earned once per unit whatever the version.
	PassedAt *time.Time `json:"passedAt,omitempty"`
	// Submits is how many Submits a Range Unit of an Exam allows; SubmitsUsed how many the person made in their sitting.
	Submits     int `json:"submits,omitempty"`
	SubmitsUsed int `json:"submitsUsed,omitempty"`
	// Checks grade the Range Unit at Submit; Attempts are the person's own on the version shown, newest first, which
	// its Check marks, hints and Submit follow. EarlierAttempts are their Attempts at the unit's key on other versions
	// of the Course, newest first: history only. Only on one Course.
	Checks          []LearnCheck `json:"checks,omitempty"`
	Attempts        []Attempt    `json:"attempts,omitempty"`
	EarlierAttempts []Attempt    `json:"earlierAttempts,omitempty"`
	// Debrief is what its Author wrote for after the pass, in Markdown: only once the person passed it, and never in an Exam.
	Debrief string `json:"debrief,omitempty"`
}

// LearnCheck is a Check as a person taking its Range Unit sees it: never its answer, VM, path, or command.
type LearnCheck struct {
	Key string `json:"key"`
	// Kind is flag or seeded_flag, which take a typed answer, or state, which Guildhall checks on the Range.
	Kind        string `json:"kind"`
	Description string `json:"description"`
	Points      int    `json:"points"`
	// Required: the Range Unit never passes without it.
	Required bool `json:"required"`
	// OpenedHints is what the person opened of its hints, in order; MoreHints how many are left to open, 0 until a Submit
	// did not pass the Check. Never in an Exam.
	OpenedHints `tstype:",extends"`
	// VM, Command, and Output are a state Check's, for staff only; a Trainee never gets them.
	VM      string `json:"vm,omitempty"`
	Command string `json:"command,omitempty"`
	Output  string `json:"output,omitempty"`
	// VM, Source, EventID, and Pattern are an events Check's, for staff only; a Trainee never gets them.
	Source  string `json:"source,omitempty"`
	EventID int    `json:"eventId,omitempty"`
	Pattern string `json:"pattern,omitempty"`
}

// OpenedHints is how far a person is in a Check's hints.
type OpenedHints struct {
	Hints     []string `json:"hints,omitempty"`
	MoreHints int      `json:"moreHints,omitempty"`
}

// HintRequest opens the next hint of a Check (POST /api/learn/courses/{slug}/units/{key}/hint). Version is the Course
// version the page shows, and Shown how many hints it shows already: the same request again opens no other.
type HintRequest struct {
	Version int64  `json:"version"`
	Check   string `json:"check"`
	Shown   int    `json:"shown"`
}

// UnitReport says what is wrong with a unit (POST /api/learn/courses/{slug}/units/{key}/report). Version is the Course
// version the page shows.
type UnitReport struct {
	Version int64  `json:"version"`
	Kind    string `json:"kind"` // unclear, wrong or outdated
	Note    string `json:"note"` // up to 500 characters, or empty
}

// HintUse is how many of a Check's hints a person opened.
type HintUse struct {
	Check  string `json:"check"`
	Opened int    `json:"opened"`
	Of     int    `json:"of"`
}

// AUSubmit is a Submit on a launch of a Range Unit's AU: the browser's ID for this action, kept for its
// retries, the unit key and Course version the page shows (a launch of another is refused, never graded for it), and
// an answer for each flag Check by its key. Nothing else: the launch names the unit, version and sitting graded.
type AUSubmit struct {
	Action  string `json:"action"`
	Unit    string `json:"unit"`
	Version int64  `json:"version"`
	// AssignmentID is the Exam sitting the page shows, 0 for ordinary learning: a launch of another sitting is refused.
	AssignmentID int64             `json:"assignmentId"`
	Answers      map[string]string `json:"answers"`
}

// SubmitRequest submits a Range Unit for grading, with an answer for each flag Check, by its key.
type SubmitRequest struct {
	Answers map[string]string `json:"answers"`
}

// Attempt is one Submit of a Range Unit, as the person who made it sees it.
type Attempt struct {
	ID        int64     `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
	// CourseID is the Course version the Attempt was made on.
	CourseID int64 `json:"courseId,omitempty"`
	// GradedAt is absent while Guildhall grades it.
	GradedAt *time.Time    `json:"gradedAt,omitempty"`
	Points   int           `json:"points"`
	Total    int           `json:"total"`
	Passed   bool          `json:"passed"`
	Results  []CheckResult `json:"results"`
	// XP is what the Attempt earned: set only on the first pass of its Range Unit.
	XP int `json:"xp,omitempty"`
	// Note says why Guildhall has not graded it yet, or, when GivenBack, why this Submit does not count.
	Note      string `json:"note,omitempty"`
	GivenBack bool   `json:"givenBack,omitempty"`
}

// CheckResult is how one Check did in an Attempt.
type CheckResult struct {
	Key    string `json:"key"`
	Passed bool   `json:"passed"`
	// Meant marks a Check that passed on the untouched Range of a test run as it should: it is there for what must not happen.
	Meant bool `json:"meant,omitempty"`
	// Reason says why the Check failed without being compared: no answer, or it could not be run.
	Reason string `json:"reason,omitempty"`
	// Found is what a state Check's command gave: its exit code, then what it printed. For staff only.
	Found string `json:"found,omitempty"`
	// Expected is a seeded flag Check's flag in the Range graded, kept as the Range may go. For staff only.
	Expected string `json:"expected,omitempty"`
	// Interrupted is what interrupted the logging an events Check's VM keeps in the window, each "<VM>: <what>".
	// For staff only.
	Interrupted []string `json:"interrupted,omitempty"`
}

// CourseTrainee is one person taking a Course, as its Trainees tab shows them: reached by an Assignment of it, or
// started it.
type CourseTrainee struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	// Classes are the names of the Classes the person learns in, in order.
	Classes []string `json:"classes"`
	// Assigned is true when an Assignment of the Course reaches the person now.
	Assigned       bool `json:"assigned"`
	CourseStanding `tstype:",extends"`
	// Attempts is how many times the person pressed Submit in the Course; LastActivity is their last Submit or launch.
	Attempts     int        `json:"attempts"`
	LastActivity *time.Time `json:"lastActivity,omitempty"`
	// Version is the version the standing measures: the one the person takes (the face, or their Exam sitting's).
	Version int32 `json:"version"`
}

// CourseStanding is how far one person is in one Course, the same on every read: measured on the version
// they take (the face, or an Exam sitting's version), against its units whose moveOn counts.
type CourseStanding struct {
	// Status is passed, in_progress, or not_started.
	Status string `json:"status"`
	// UnitsPassed is how many of the Units the person satisfied on that version.
	UnitsPassed int `json:"unitsPassed"`
	// Units is how many units of that version count: those whose moveOn is not NotApplicable.
	Units int `json:"units"`
	// PassedAt is when the person passed the Course: when its last counted unit was satisfied.
	PassedAt *time.Time `json:"passedAt,omitempty"`
	// PastDue is true when they have not passed, an Assignment of the Course that reaches them is past its due date, and no
	// other has one still ahead. On the page of a Class only what that Class was assigned counts.
	PastDue bool `json:"pastDue"`
	// Submits of SubmitsAllowed are used in an Exam that waits for review; only a Class's grid has them, and only then.
	Submits        int `json:"submits,omitempty"`
	SubmitsAllowed int `json:"submitsAllowed,omitempty"`
}

// TraineeAttempts is every Attempt one person made in a Course, for staff, by Range Unit.
type TraineeAttempts struct {
	Email  string `json:"email"`
	Avatar string `json:"avatar"`
	// Units are the latest Approved version's Range Units in order, then any unit of an older version they made an Attempt at.
	Units []TraineeUnit `json:"units"`
	// Standing is the person's standing in the Course, as every other read shows it.
	Standing CourseStanding `json:"standing"`
	// Sittings are an Exam's sittings of the person, latest first: the one Standing measures (Current), and the earlier
	// ones with their own Reviews, history that counts nothing toward it. Empty outside an Exam.
	Sittings []TraineeSitting `json:"sittings"`
	// Activities are the measured version's units played as activities, in package order: no Range Unit.
	Activities []TraineeActivity `json:"activities"`
	// MeasuredID and MeasuredVersion name the version Standing and Activities measure, which may not be the one asked
	// for: its Timeline is the evidence behind them.
	MeasuredID      int64 `json:"measuredId"`
	MeasuredVersion int32 `json:"measuredVersion"`
}

// TraineeActivity is one activity of a person's measured version: whether it counts and is satisfied, and
// for a quiz the submissions recorded in the person's registration with the best scaled score of one.
type TraineeActivity struct {
	// Key names it as the version report does: a generated unit's key, else a publisher's AU's title.
	Key string `json:"key"`
	// Title is its title in the measured version.
	Title string `json:"title"`
	Kind  string `json:"kind"`
	// Counted is false for an activity whose moveOn counts nothing (practice in an Exam or a CTF, or a page to watch).
	Counted     bool       `json:"counted"`
	Satisfied   bool       `json:"satisfied"`
	SatisfiedAt *time.Time `json:"satisfiedAt,omitempty"`
	// Submissions and Best are a quiz's: how many were recorded, and the best score as a percentage, absent when
	// no score was recorded.
	Submissions int  `json:"submissions"`
	Best        *int `json:"best,omitempty"`
}

// TraineeSitting is one sitting of an Exam: the Assignment it is sat through, the version it is taken on (0 before it
// started), and its Review once signed off.
type TraineeSitting struct {
	AssignmentID int64      `json:"assignmentId"`
	Version      int32      `json:"version"`
	Current      bool       `json:"current"`
	Submits      int        `json:"submits"`
	Ended        bool       `json:"ended"`
	Result       string     `json:"result,omitempty"`
	SignedBy     string     `json:"signedBy,omitempty"`
	SignedAt     *time.Time `json:"signedAt,omitempty"`
}

// TraineeUnit is one Range Unit with one person's Attempts at it, newest first.
type TraineeUnit struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	// PassedAt is when the unit was satisfied on the version measured; EarnedAt when the person first passed it on any
	// version, the pass their XP came of: history, which counts nothing toward this version.
	PassedAt *time.Time     `json:"passedAt,omitempty"`
	EarnedAt *time.Time     `json:"earnedAt,omitempty"`
	Attempts []StaffAttempt `json:"attempts"`
	// Hints are the Checks whose hints the person opened, on the version measured.
	Hints []HintUse `json:"hints,omitempty"`
}

// Review is one person's sitting of an Exam, ready for an Instructor to sign off.
type Review struct {
	AssignmentID int64  `json:"assignmentId"`
	PersonID     int64  `json:"personId"`
	Email        string `json:"email"`
	Avatar       string `json:"avatar"`
	// Course is the Exam's slug; CourseID and Title are of its latest Approved version.
	Course   string `json:"course"`
	CourseID int64  `json:"courseId"`
	Title    string `json:"title"`
	// OpensOn and ClosesOn are the Assignment's days, YYYY-MM-DD.
	OpensOn  string `json:"opensOn"`
	ClosesOn string `json:"closesOn"`
	// ReadyAt is when it became ready for review, and Why says how: submits (every Range Unit used its Submits),
	// ended (an Instructor ended it, EndedBy), or closed (its close day passed).
	ReadyAt time.Time `json:"readyAt"`
	Why     string    `json:"why"`
	EndedBy string    `json:"endedBy,omitempty"`
	// Submits is how many Submits the person made, of SubmitsAllowed in all its Range Units.
	Submits        int `json:"submits"`
	SubmitsAllowed int `json:"submitsAllowed"`
	// CouldRead says why the person could read the Exam's answers, to go after their name, as "is an Instructor and
	// could read this Exam's answers": a staff role they have or had since they began, or a hand in the Exam. Empty when
	// Guildhall knows of no way. It is for the signer to weigh and stops nothing.
	CouldRead string `json:"couldRead,omitempty"`
}

// ExamReview is one sitting with every Attempt made through it, and the sign-off once it is made.
type ExamReview struct {
	Review `tstype:",extends"`
	// Result is passed or failed once signed off, by SignedBy at SignedAt, with the Note they gave; empty before.
	Result   string     `json:"result,omitempty"`
	Note     string     `json:"note,omitempty"`
	SignedBy string     `json:"signedBy,omitempty"`
	SignedAt *time.Time `json:"signedAt,omitempty"`
	// WhyNot says why the person asking may not sign it off, though it is ready: they sat it. Empty when they may.
	WhyNot string `json:"whyNot,omitempty"`
	// Units are the Exam's Range Units in order, each with the Attempts made through this Assignment, newest first.
	Units []TraineeUnit `json:"units"`
}

// SignOff is an Instructor's decision on an Exam: passed or failed, with an optional note for the Trainee.
type SignOff struct {
	Result string `json:"result"`
	Note   string `json:"note"`
}

// StaffAttempt is an Attempt as staff see it: each Check's result beside what the Check expected and what was found.
type StaffAttempt struct {
	ID        int64      `json:"id"`
	CreatedAt time.Time  `json:"createdAt"`
	GradedAt  *time.Time `json:"gradedAt,omitempty"`
	Points    int        `json:"points"`
	Total     int        `json:"total"`
	Passed    bool       `json:"passed"`
	XP        int        `json:"xp,omitempty"`
	// CourseVersion is the Course version that graded it, whose Checks the results are of.
	CourseVersion int32 `json:"courseVersion"`
	// Sitting is the Exam sitting (its Assignment) it was made in; 0 outside an Exam.
	Sitting int64              `json:"sitting,omitempty"`
	Results []StaffCheckResult `json:"results"`
	// Interrupted marks an Attempt during which the logging an events Check reads was stopped, reconfigured, or
	// cleared: what was interrupted, each "<VM>: <what>". Absent when nothing was.
	Interrupted []string `json:"interrupted,omitempty"`
	// Note says why it is not graded yet, or, when GivenBack, why this Submit does not count.
	Note      string `json:"note,omitempty"`
	GivenBack bool   `json:"givenBack,omitempty"`
}

// StaffCheckResult is one Check's result in an Attempt, with the Check.
type StaffCheckResult struct {
	Key         string `json:"key"`
	Kind        string `json:"kind"`
	Description string `json:"description"`
	Points      int    `json:"points"`
	// Expect is match or no_match.
	Expect   string `json:"expect"`
	Required bool   `json:"required"`
	Passed   bool   `json:"passed"`
	Reason   string `json:"reason,omitempty"`
	// Expected is a flag's answer, the seeded flag, for a state Check "exit 0" and the output it must print, or for
	// an events Check its source, event ID, and pattern. Found is the answer typed, what the state Check's command
	// gave (its exit code, then what it printed), or how many events matched, with the first few.
	Expected string `json:"expected"`
	Found    string `json:"found"`
	// VM is a state or events Check's; Command is a state Check's.
	VM      string `json:"vm,omitempty"`
	Command string `json:"command,omitempty"`
}

// ClassProgress shows members' progress on work assigned to this Class.
type ClassProgress struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Yours and Instructors are as a Class's.
	Yours       bool          `json:"yours"`
	Instructors []ClassMember `json:"instructors"`
	// Campaigns are the Campaigns naming the Class, oldest first.
	Campaigns []ClassCampaign `json:"campaigns"`
	// Courses lists the Courses taken by at least one member and assigned to this Class
	// directly or through a Campaign, sorted by title.
	Courses []ClassCourse         `json:"courses"`
	Members []ClassMemberProgress `json:"members"`
}

// ClassCourse is one column of a Class's grid.
type ClassCourse struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
	// Units counts the Units required by the latest Approved version.
	Units int `json:"units"`
	// Assigned is true for a direct Course assignment, even if a Campaign also includes it.
	Assigned bool `json:"assigned"`
}

// ClassMemberProgress is one row of a Class's grid.
type ClassMemberProgress struct {
	ID      int64                     `json:"id"`
	Email   string                    `json:"email"`
	Avatar  string                    `json:"avatar"`
	XP      int                       `json:"xp"`
	Courses map[string]CourseStanding `json:"courses"`
	// Campaigns are the member's progress in each of the Class's Campaigns, in its order.
	Campaigns []CampaignProgress `json:"campaigns"`
	// Ranges are those the member holds now that the viewer may open.
	Ranges []AssignedRange `json:"ranges"`
}

// CourseFiles is every file of a Course version as stored at Submit, and for a Candidate the same of the
// last Approved version, for the review's diff.
type CourseFiles struct {
	Files []ContentFile `json:"files"`
}

// CourseUnit is one activity of a Course, in course.yml's words, in JSON too: a page, a knowledge check, a quiz, or
// a Range Unit, by Kind. The yaml tags also name the generated TypeScript fields, so the two must agree.
type CourseUnit struct {
	// Kind is page, knowledge_check, quiz, flashcards, or range. A unit written without one is a short page (Page set) or Range
	// Unit; once read, every unit has its Kind and its Key.
	Kind string `json:"kind" yaml:"kind,omitempty"`
	// Page is a Markdown file in the Course folder.
	Page string `json:"page,omitempty" yaml:"page,omitempty"`
	// Key names the unit for good, unique in its Course. A short page has none written; its key is page:<page>, with
	// :<n> added for the n-th time the same page is named.
	Key   string `json:"key,omitempty" yaml:"key,omitempty"`
	Title string `json:"title" yaml:"title"`
	// MoveOn is the cmi5 rule that satisfies the unit: Completed, Passed, CompletedAndPassed, CompletedOrPassed, or
	// NotApplicable.
	MoveOn string `json:"move_on,omitempty" yaml:"move_on,omitempty"`
	// Media is a page's audio and video, each with its text alternatives.
	Media []Media `json:"media,omitempty" yaml:"media,omitempty"`
	// Sheet marks a page made to be kept beside the keyboard, such as a list of commands.
	Sheet bool `json:"sheet,omitempty" yaml:"sheet,omitempty"`
	// Cards are the flashcards of a unit of that kind, in order.
	Cards []Card `json:"cards,omitempty" yaml:"cards,omitempty"`
	// Questions are a knowledge check's or a quiz's, in order.
	Questions []Question `json:"questions,omitempty" yaml:"questions,omitempty"`
	// Blueprint is the id of the Blueprint whose Approved version the Range Unit launches.
	Blueprint string `json:"blueprint,omitempty" yaml:"blueprint,omitempty"`
	// Instructions is a Markdown file in the Course folder.
	Instructions string `json:"instructions,omitempty" yaml:"instructions,omitempty"`
	// Summary is one line on what the Trainee does in the Range Unit, shown before launch.
	Summary string `json:"summary,omitempty" yaml:"summary,omitempty"`
	// Minutes is about how long the Range Unit's work takes once its Range is up.
	Minutes int `json:"minutes,omitempty" yaml:"minutes,omitempty"`
	// PassMark is the share of points that passes, above 0 and at most 1.
	PassMark float64 `json:"pass_mark,omitempty" yaml:"pass_mark,omitempty"`
	// Submits is how many Submits a Range Unit of an Exam allows, 1 unless set; only an Exam takes it.
	Submits int `json:"submits,omitempty" yaml:"submits,omitempty"`
	// RequireDomain is the Windows member VM whose domain connection must work before Submit.
	RequireDomain string `json:"require_domain,omitempty" yaml:"require_domain,omitempty"`
	// Debrief is Markdown a learner reads beside their result once they passed the Range Unit.
	Debrief string  `json:"debrief,omitempty" yaml:"debrief,omitempty"`
	Checks  []Check `json:"checks,omitempty" yaml:"checks,omitempty"`
}

// Media is one audio or video file a page plays, by its extension, with a one-line text alternative, and captions
// (a WebVTT file) or a transcript (a Markdown file): video needs either, audio a transcript.
type Media struct {
	File       string `json:"file" yaml:"file"`
	Alt        string `json:"alt" yaml:"alt"`
	Captions   string `json:"captions,omitempty" yaml:"captions,omitempty"`
	Transcript string `json:"transcript,omitempty" yaml:"transcript,omitempty"`
}

// Card is one flashcard: what it asks, and what is on its back.
type Card struct {
	Key   string `json:"key" yaml:"key"`
	Front string `json:"front" yaml:"front"`
	Back  string `json:"back" yaml:"back"`
}

// Question is one question of a knowledge check or a quiz. Weight is what it counts in a quiz, 1 unless set.
type Question struct {
	Key string `json:"key" yaml:"key"`
	// Kind is fill_in (a short answer the learner types) or ordering (Choices to put in order); empty for a single choice.
	Kind   string `json:"kind,omitempty" yaml:"kind,omitempty"`
	Prompt string `json:"prompt" yaml:"prompt"`
	Weight *int   `json:"weight,omitempty" yaml:"weight,omitempty"`
	// Choices are what a single choice offers, or the steps of an ordering, in a right order.
	Choices []Choice `json:"choices,omitempty" yaml:"choices,omitempty"`
	// Answer is the key of the right Choice of a single choice.
	Answer string `json:"answer,omitempty" yaml:"answer,omitempty"`
	// Answers are the texts a fill-in accepts: case does not count, nor how many spaces stand together or at the ends.
	Answers []string `json:"answers,omitempty" yaml:"answers,omitempty"`
	// Orders are the other right orders of an ordering, each the keys of all its Choices with commas between them.
	Orders []string `json:"orders,omitempty" yaml:"orders,omitempty"`
	// Feedback is shown after an answer to a fill-in or an ordering of a knowledge check.
	Feedback string `json:"feedback,omitempty" yaml:"feedback,omitempty"`
}

// Choice is one answer a Question offers, with the Feedback shown once it is picked; a knowledge check's needs one.
type Choice struct {
	Key      string `json:"key" yaml:"key"`
	Text     string `json:"text" yaml:"text"`
	Feedback string `json:"feedback,omitempty" yaml:"feedback,omitempty"`
}

// Check grades one thing in a Range Unit.
type Check struct {
	Key string `json:"key" yaml:"key"`
	// Kind is flag (Answer), seeded_flag (a secret per Range written to Path on VM), state (Command run on VM), or
	// events (VM's Source log read for Pattern).
	Kind        string `json:"kind" yaml:"kind"`
	Description string `json:"description" yaml:"description"`
	Points      int    `json:"points" yaml:"points"`
	// Expect is match or no_match.
	Expect   string `json:"expect" yaml:"expect"`
	Required bool   `json:"required" yaml:"required"`
	// Hints lead a learner on after a Submit the Check did not pass, opened one at a time in this order.
	Hints   []string `json:"hints,omitempty" yaml:"hints,omitempty"`
	Answer  string   `json:"answer,omitempty" yaml:"answer,omitempty"`
	VM      string   `json:"vm,omitempty" yaml:"vm,omitempty"`
	Path    string   `json:"path,omitempty" yaml:"path,omitempty"`
	Command string   `json:"command,omitempty" yaml:"command,omitempty"`
	// Output, when set, is what a state Check's command must print, spaces at the ends ignored.
	Output string `json:"output,omitempty" yaml:"output,omitempty"`
	// Source is the log an events Check reads on VM: sysmon, security, or powershell on Windows, auditd or journal
	// on Linux. EventID narrows a Windows source to one event ID. Pattern is a regular expression matched in
	// Guildhall against each event's text, never sent to the VM.
	Source  string `json:"source,omitempty" yaml:"source,omitempty"`
	EventID int    `json:"event_id,omitempty" yaml:"event_id,omitempty"`
	Pattern string `json:"pattern,omitempty" yaml:"pattern,omitempty"`
}

// Range is one Range Guildhall created, as the Ranges page shows it.
type Range struct {
	SimulationID int64 `json:"simulationId,omitempty"`
	Release      int64 `json:"release,omitempty"`

	Simulation       bool   `json:"simulation,omitempty"`
	ID               int64  `json:"id"`
	Blueprint        string `json:"blueprint"`
	BlueprintVersion string `json:"blueprintVersion"`
	// Owner is the email of the person the Range belongs to.
	Owner string `json:"owner"`
	// Number is the Ludus Range number (its network is 10.Number.0.0/16), 0 until chosen.
	Number int `json:"number"`
	// State is queued (waiting in the Launch Queue for the Server Budget or a deploy slot), launching, deploying,
	// snapshotting (a Range Unit's, before it is let in), deployed, resetting, failed, or destroying.
	State string `json:"state"`
	// Position is a queued Range's place in the Launch Queue, from 1; absent otherwise.
	Position int    `json:"position,omitempty"`
	Error    string `json:"error"`
	// Progress is how far its launch is, or where it failed; absent otherwise.
	Progress *Progress `json:"progress,omitempty"`
	// Why is what the deploy log says of why it failed. That log can hold flags and logins, so only those who may read it get
	// this; for anyone else it is absent.
	Why string `json:"why,omitempty"`
	// Since is when the Range came into its State.
	Since     time.Time `json:"since"`
	CreatedAt time.Time `json:"createdAt"`
	// EndsAt is when Guildhall destroys the Range; absent while Range Lifetime is off.
	EndsAt *time.Time `json:"endsAt,omitempty"`
	// Extended is true once the owner extended it: from then on they may again only while Warning is true.
	Extended bool `json:"extended"`
	// Warning is true in the last hour before EndsAt.
	Warning bool `json:"warning"`
	// Login is the Workstation's generic login; absent when the Range has no Workstation.
	// Other VMs' credentials are never shown.
	Login *Login `json:"login,omitempty"`
	// Course and Unit name the Range Unit the Range was launched for; empty for one launched by itself.
	Course string `json:"course,omitempty"`
	Unit   string `json:"unit,omitempty"`
	// CourseTitle is what the version it was launched for is called; only a list of Ranges has it.
	CourseTitle string `json:"courseTitle,omitempty"`
	// UnitTitle is that Range Unit's title, on the same list.
	UnitTitle string `json:"unitTitle,omitempty"`
	// CourseClosed is true when the person may not open that Course now, such as once its Assignment was removed.
	CourseClosed bool `json:"courseClosed,omitempty"`
}

// Progress is how far a launch is, in Guildhall's own words.
type Progress struct {
	// Step is the one it is at, from 1, of Steps in all; Says names it.
	Step  int    `json:"step"`
	Steps int    `json:"steps"`
	Says  string `json:"says"`
	// Began is when Ludus began on it; absent until then.
	Began *time.Time `json:"began,omitempty"`
	// UsualSeconds is how long a launch of this Range design usually takes from there; absent before the first one ended.
	UsualSeconds int `json:"usualSeconds,omitempty"`
}

// OutsideRange is a Range made outside Guildhall, such as with a staff member's own Ludus key, as the Ranges page shows it:
// read-only, while an Admin has TrackOutsideRanges on. Guildhall never destroys one.
type OutsideRange struct {
	// RangeID is the Ludus Range ID.
	RangeID string `json:"rangeId"`
	Number  int    `json:"number"`
	// State is not deployed, deploying, deployed, failed, or destroying, as Ludus reports it.
	State string `json:"state"`
	// Owner is the email of the person whose Ludus user holds it; empty when no Ludus user does.
	Owner string `json:"owner"`
}

type Login struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type LaunchRequest struct {
	BlueprintID int64 `json:"blueprintId"`
	// Workstation is the template chosen from the Blueprint's allowed list; empty means its default.
	Workstation string `json:"workstation"`
}

// LogLines is one server-sent event of a Range's deploy log: lines new since the last event.
type LogLines struct {
	Text string `json:"text"`
}

// Topology is a Range's network: its VMs, with their power and addresses as Ludus reports them now.
type Topology struct {
	VMs     []VM    `json:"vms"`
	Network Network `json:"network"`
}

// DestroyRequest destroys a Range. UseSubmit confirms that an Exam's Submit still waiting on it counts as used, which the
// refusal submit_waits asks its owner.
type DestroyRequest struct {
	UseSubmit bool `json:"useSubmit,omitempty"`
}

// PowerRequest powers every VM of a Range on or off.
type PowerRequest struct {
	On bool `json:"on"`
}

// Console opens a VNC console of a Range's Workstation: a WebSocket at Path, logged in with
// Password. It has no clipboard. Path works once.
type Console struct {
	Path     string `json:"path"`
	Password string `json:"password"`
}

// Desktop opens the remote desktop of a Range's Workstation: a WebSocket at Path that speaks RDCleanPath, and the login the
// Workstation ships with. It fits the window and has a clipboard. Path works once.
type Desktop struct {
	Path     string `json:"path"`
	Username string `json:"username"`
	Password string `json:"password"`
	// Windows takes the login before it shows anything (Network Level Authentication); xrdp takes it with the first screen.
	Windows bool `json:"windows"`
}

// Person is one person on the People page.
type Person struct {
	ID           int64  `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	IsAdmin      bool   `json:"isAdmin"`
	IsInstructor bool   `json:"isInstructor"`
	IsAuthor     bool   `json:"isAuthor"`
	Disabled     bool   `json:"disabled"`
	Avatar       string `json:"avatar"`
	// Invited is true until the person uses their invite link or signs in through OIDC.
	Invited bool `json:"invited"`
	// YourInvite is true while the person has not used the invite and whoever asks may take it back: who made it, and an Admin.
	YourInvite bool `json:"yourInvite"`
	// InvitedBy is who first invited them, while that person is here: their link may have been used by whoever had it.
	InvitedBy string `json:"invitedBy,omitempty"`
	// SSOLinked is true while a single sign-on identity at the configured issuer is linked to the person; one linked at
	// an earlier OIDC_ISSUER does not count.
	SSOLinked bool `json:"ssoLinked"`
	// SSOLinkOpen is true while an Admin lets the person's next verified single sign-on link them, once.
	SSOLinkOpen bool `json:"ssoLinkOpen"`
	// LudusUserID is empty until the person's first launch or a link.
	LudusUserID string `json:"ludusUserID"`
	// LudusUserUnsure is true while Ludus may hold a user Guildhall asked it to make and never heard of again.
	LudusUserUnsure bool `json:"ludusUserUnsure"`
	// LudusUserLinked is true when an Admin linked an existing Ludus user, which Guildhall never deletes.
	LudusUserLinked bool `json:"ludusUserLinked"`
	// Deleting is true from an Admin's Delete until the person is gone, once their Ranges and Ludus user are.
	Deleting bool `json:"deleting"`
	// Erasing is true from an Admin's Erase until they are gone, with their records and their name.
	Erasing bool `json:"erasing"`
	// XP is what the person earned; only staff see another person's.
	XP int `json:"xp"`
	// ClassIDs are the Classes the person learns in.
	ClassIDs []int64 `json:"classIds"`
	// WindowsGrader is what Ludus last reported of the person's own ansible.windows, which the grader's Windows
	// tasks run; absent until Guildhall has looked.
	WindowsGrader *Receipt `json:"windowsGrader,omitempty"`
	// LMS is the ID of the LMS whose account this is, and Actor the account's name there; such a person signs in from there only.
	LMS   int64  `json:"lms,omitempty"`
	Actor string `json:"actor,omitempty"`
}

// Receipt is what Ludus reported of a person's own copy of a collection: State is stock (the version Ludus installs
// into every user, Expected), changed (Version is another), missing (Ludus lists none) or unknown (listed with no
// version, or Ludus is a version whose stock Guildhall does not know). It names a version, never proves the files.
type Receipt struct {
	State     string    `json:"state"`
	Version   string    `json:"version"`
	Expected  string    `json:"expected"`
	CheckedAt time.Time `json:"checkedAt"`
}

// SessionsRevoked is what an Admin's revoke-all ended: every login but the Admin's own.
type SessionsRevoked struct {
	Ended int64 `json:"ended"`
}

// SSOLink opens or closes a person's single sign-on link.
type SSOLink struct {
	Open bool `json:"open"`
}

// Class is a named group of people, as the Classes page lists it.
type Class struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Yours is true for who chooses who is in it: its Instructors, and an Admin.
	Yours bool `json:"yours"`
	// Instructors teach it. There is none once each of them was disabled, deleted or lost the role.
	Instructors []ClassMember `json:"instructors"`
	Members     []ClassMember `json:"members"`
	// Assigned are the Assignments that name it, newest first.
	Assigned []ClassAssignment `json:"assigned"`
	// OrganizationID is the Organization whose Owners choose its learners too, 0 for none, and Organization its name.
	OrganizationID int64  `json:"organizationId"`
	Organization   string `json:"organization"`
}

// ClassAssignment is an Assignment that names a Class.
type ClassAssignment struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	// Alone is true when it names nobody else, so without the Class it reaches nobody.
	Alone bool `json:"alone"`
}

// ClassMember is one person in a Class.
type ClassMember struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

// ClassRequest makes or renames a Class.
type ClassRequest struct {
	Name string `json:"name"`
	// OrganizationID is the Organization whose Owners choose its learners too: 0 for none, and absent to leave it.
	OrganizationID *int64 `json:"organizationId,omitempty"`
}

// ClassLearner has a person learn in a Class, or learn in it no more. Their other Classes stay as they are.
type ClassLearner struct {
	PersonID int64 `json:"personId"`
	Learns   bool  `json:"learns"`
}

// ClassInstructor has a person teach a Class, or teach it no more.
type ClassInstructor struct {
	PersonID int64 `json:"personId"`
	Teaches  bool  `json:"teaches"`
}

// PersonUpdate is what an Admin sets of a person on the People page.
type PersonUpdate struct {
	IsAdmin      bool `json:"isAdmin"`
	IsInstructor bool `json:"isInstructor"`
	IsAuthor     bool `json:"isAuthor"`
	Disabled     bool `json:"disabled"`
}

// InviteRequest invites the people of a list, or with Check only says what that would do.
type InviteRequest struct {
	// List is the emails as they were pasted or read from a CSV file, one or more to a line. Where the first line names a
	// column email, only that column is read.
	List string `json:"list"`
	// ClassID is the Class they join; 0 for none.
	ClassID int64 `json:"classId"`
	// Renew also makes a new link for those whose earlier one still works, and ends that one.
	Renew bool `json:"renew"`
	Check bool `json:"check"`
	// Days is how long the links work, 1 to 30; absent for 14.
	Days int `json:"days,omitempty"`
	// Seen is Invited.Seen of each person as the Check answered it, by email. Whoever is no longer as they were then is
	// left alone and reported. Without it nothing is compared.
	Seen map[string]string `json:"seen,omitempty"`
}

// InviteList is what an InviteRequest did, or with Check would do.
type InviteList struct {
	People []Invited   `json:"people"`
	Wrong  []WrongLine `json:"wrong"`
	// ExpiresAt is when the links made stop working; absent on a Check.
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
}

// Invited is one person of the list.
type Invited struct {
	Email string `json:"email"`
	// ID is theirs once they belong to the Organization asked for.
	ID int64 `json:"id,omitempty"`
	// State is how they were found: new, open (their earlier invite still works), expired (it ran out), account (they have
	// one), disabled (before they used their invite) or deleting.
	State string `json:"state"`
	// Link is true when they get a link: who is new, and of those who Renews, whose invite ran out, or with Renew every one.
	Link bool `json:"link"`
	// Renews is true when they have not used their invite and whoever asks may make a new link: who invited them, and an Admin.
	Renews bool `json:"renews"`
	// URL is that link, once it is made. It is shown this once.
	URL string `json:"url,omitempty"`
	// In are the names of the Classes they learn in already, which stay as they are.
	In []string `json:"in"`
	// Joins is true when they are put in the Class asked for too. Why says why someone is not.
	Joins bool   `json:"joins"`
	Why   string `json:"why,omitempty"`
	// Name is the name they chose, where whoever asks may know it.
	Name string `json:"name,omitempty"`
	// Member is true when they belong to the Organization asked for, and Enters when they are added to it.
	Member bool `json:"member,omitempty"`
	Enters bool `json:"enters,omitempty"`
	// Seen says how they were found, for the request that confirms it.
	Seen string `json:"seen"`
	// Failed is true when nothing was done for them, for the reason in Why. The others of the list are done.
	Failed bool `json:"failed,omitempty"`
}

// Chosen is a person picked for a change of several, and how the Check found them.
type Chosen struct {
	ID   int64  `json:"id"`
	Seen string `json:"seen,omitempty"`
}

// ChangeRequest changes several people at once, or with Check only says what that would do. At most 200.
type ChangeRequest struct {
	People []Chosen `json:"people"`
	Check  bool     `json:"check"`
	// Do is what happens to each. In an Organization or a team: add (who has an account, from OrgAccounts), assign (TargetID is the Work Role),
	// learn and unlearn (the Class), join and move (the team), own, disown and remove. In a Class: learn and unlearn.
	Do       string `json:"do"`
	TargetID int64  `json:"targetId,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// Change is what a ChangeRequest does to one person.
type Change struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
	// Now and Then are where they stand and where they would, in words.
	Now  string `json:"now"`
	Then string `json:"then"`
	// Changes is true when something changes for them. Why says why not, or what else happens.
	Changes bool   `json:"changes"`
	Why     string `json:"why,omitempty"`
	Seen    string `json:"seen"`
	// Done is true once it is made, and Failed when it was not, for the reason in Why.
	Done   bool `json:"done"`
	Failed bool `json:"failed"`
	// Refused is true when it cannot be done for them, for the reason in Why, also while it is only looked at.
	Refused bool `json:"refused,omitempty"`
}

// WrongLine is a line of the list nobody can be invited from.
type WrongLine struct {
	Line int    `json:"line"`
	Text string `json:"text"`
	Why  string `json:"why"`
}

// Invite is a link to set a new password, which whoever made it copies and hands over; Guildhall sends no email.
type Invite struct {
	Email     string    `json:"email"`
	URL       string    `json:"url"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// AcceptInviteRequest sets the password of whoever holds the link, an invite's or a reset link's.
type AcceptInviteRequest struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

type LinkRequest struct {
	LudusUserID string `json:"ludusUserID"`
}

type PasswordRequest struct {
	Current  string `json:"current"`
	Password string `json:"password"`
}

// Page is the beginning of a long list, of what a search and a filter find in it.
type Page[T any] struct {
	Items []T `json:"items"`
	// Total is how many there are, whatever is searched for, and Found how many the search and the filter find.
	Total int `json:"total"`
	Found int `json:"found"`
	// Counts are how many of Total each filter of the list takes.
	Counts map[string]int `json:"counts"`
}

// CourseRow is a Course in the list of them, once whatever its versions.
type CourseRow struct {
	// Shown is the version that matters: the published one, else the newest in review, else the newest of the rest.
	Shown Course `json:"shown"`
	// Newer is a version in review that is newer than the published one.
	Newer *Course `json:"newer,omitempty"`
	// Twin is true when another Course has the same title.
	Twin bool `json:"twin"`
	// Ranks are those its Range Units launch at, by Range design: the published version's, and none until there is one.
	Ranks map[string]string `json:"ranks"`
	// Banner is true when the version shown brought a picture of its own. Tags are its own, and Design is the published
	// Range design it launches first, whose picture stands for it otherwise.
	Banner bool          `json:"banner"`
	Tags   []string      `json:"tags"`
	Design *CourseDesign `json:"design,omitempty"`
}

// CourseDesign is what the picture of a Range design is chosen by.
type CourseDesign struct {
	ID     int64    `json:"id"`
	Banner bool     `json:"banner"`
	Tags   []string `json:"tags"`
	VMs    []VM     `json:"vms"`
}

// TeachingCounts is how far people are in each Course and each Class, in sums (GET /api/teaching/counts): what the cards of
// Teach show besides what their lists hold.
type TeachingCounts struct {
	Courses []CourseCount `json:"courses"`
	Classes []ClassCount  `json:"classes"`
}

// CourseCount is how many take a Course, and how many of them passed or are at work in it.
type CourseCount struct {
	Slug     string `json:"slug"`
	People   int    `json:"people"`
	Passed   int    `json:"passed"`
	UnderWay int    `json:"underWay"`
}

// ClassCount is what a Class was assigned, its Campaigns' Courses among it, taken once for each member: Passed of All, and
// how many members are past due in one of them. Last is when one of them last worked on it.
type ClassCount struct {
	ID      int64      `json:"id"`
	Courses int        `json:"courses"`
	Passed  int        `json:"passed"`
	All     int        `json:"all"`
	PastDue int        `json:"pastDue"`
	Last    *time.Time `json:"last,omitempty"`
}

// DesignRow is a Range design in the list of them, as CourseRow is a Course.
type DesignRow struct {
	Shown Blueprint  `json:"shown"`
	Newer *Blueprint `json:"newer,omitempty"`
	// Waits is true while any version of it is in review.
	Waits bool `json:"waits"`
}

// RangesPage is everyone's Ranges, for an Admin.
type RangesPage struct {
	// Ranges counts them by state.
	Ranges Page[Range] `json:"ranges"`
	// NextEnd is when the first of them all ends; absent when none does.
	NextEnd *time.Time `json:"nextEnd,omitempty"`
}

// Assignment is a Course or Blueprint for people and Classes, or a Campaign for one Class.
type Assignment struct {
	ID int64 `json:"id"`
	// Kind is course, blueprint or campaign. Slug names a Course or Blueprint across its versions.
	Kind string `json:"kind"`
	Slug string `json:"slug"`
	// Title names the Campaign, Course or Blueprint.
	Title string `json:"title"`
	// Style is course, ctf or exam for a Course and empty otherwise.
	Style string `json:"style"`
	// Units lists the Course's units or the Blueprint alone. A Campaign uses Steps.
	Units []AssignmentUnit `json:"units"`
	// CourseID and Version are the Course release a person starting now takes. Zero for a Blueprint or Campaign.
	CourseID int64 `json:"courseId,omitempty"`
	Version  int32 `json:"version,omitempty"`
	// Newer is the Course's newest release when the Assignment gives an older one: it moves nobody by itself.
	Newer *NewerRelease `json:"newer,omitempty"`
	// OpensOn, ClosesOn, and DueOn are days as YYYY-MM-DD, empty when not set. A launch is refused outside
	// OpensOn to ClosesOn; DueOn only marks who is past due.
	OpensOn  string `json:"opensOn"`
	ClosesOn string `json:"closesOn"`
	DueOn    string `json:"dueOn"`
	// Open is true when a launch through it is possible today.
	Open      bool      `json:"open"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
	// To says whom it names, in words.
	To string `json:"to"`
	// Classes are the Classes it names, by name.
	Classes []AssignedClass `json:"classes"`
	// People are everyone it reaches now: those it names, and the members of its Classes today.
	People []AssignedPerson `json:"people"`
	// Kept says why it can be neither removed nor pointed at another Course: someone started an Exam through it.
	Kept string `json:"kept,omitempty"`
	// Completed says that someone completed the Campaign, so no Course can be added to it.
	Completed bool `json:"completed,omitempty"`
	// Goal and Steps are a Campaign's (Kind campaign, Slug empty, Title its own): what its Class works toward, and its
	// Courses in order, each named. Absent for other Assignments.
	Goal  string         `json:"goal,omitempty"`
	Steps []CampaignStep `json:"steps,omitempty"`
	// Gaps alert staff to a Campaign's Courses that have no live version now (retired, or an Exam or a
	// CTF): each still counts as required, so nobody finishes it until one is approved.
	Gaps []string `json:"gaps,omitempty"`
}

// AssignmentRow is an Assignment in the list of them: how far its people are in numbers.
type AssignmentRow struct {
	// Assignment is without its People, whom only its own page lists.
	Assignment Assignment `json:"assignment"`
	// People is how many it reaches now, Done how many of them passed the Course or launched the Range design, and
	// PastDue how many are past due.
	People  int `json:"people"`
	Done    int `json:"done"`
	PastDue int `json:"pastDue"`
	// Email is the one person's, when it reaches one.
	Email string `json:"email,omitempty"`
}

// NewerRelease is a Course release published after the one an Assignment gives.
type NewerRelease struct {
	CourseID int64 `json:"courseId"`
	Version  int32 `json:"version"`
}

// CourseMove gives the Course release named in the address to who has not started the Course yet, through Assignment
// AssignmentID or, when that is 0, every one; and with Everyone also to who started it and has not passed.
type CourseMove struct {
	AssignmentID int64 `json:"assignmentId"`
	Everyone     bool  `json:"everyone"`
}

// CourseMoved is what a CourseMove did: how many who started went on to the release, and how many stayed on the one they
// passed or sit an Exam on.
type CourseMoved struct {
	Moved int `json:"moved"`
	Kept  int `json:"kept"`
}

// CampaignReceipt is a person's completion of a Campaign: when Guildhall first verified every Course passed,
// and the Course versions, by position, it was completed on. A later Approval, retirement or removal never changes it.
type CampaignReceipt struct {
	CompletedAt time.Time `json:"completedAt"`
	Versions    []int     `json:"versions"`
}

// CampaignStep is one Course of a Campaign, at its place in the order.
type CampaignStep struct {
	// Position is its place, from 1.
	Position int `json:"position"`
	// Slug and Title name the Course. On a Trainee's Home both are absent while the Campaign keeps it locked and
	// nothing else lets them see it: a Campaign never discloses a Private Course's title.
	Slug  string `json:"slug,omitempty"`
	Title string `json:"title,omitempty"`
	// Style is course or ctf, when Slug is shown: a CTF is taken in the Arena.
	Style string `json:"style,omitempty"`
	// Locked is true, on Home, while the Campaign does not open the Course to the person: each Course after the first
	// one that does not count for them yet.
	Locked bool `json:"locked"`
	// Status is the person's standing in it as CourseStanding says it, on Home and only when Slug is shown.
	Status string `json:"status,omitempty"`
	// Version is the Course version the person's standing in it measures, which their evidence is of, when Status is.
	Version int32 `json:"version,omitempty"`
}

// CampaignProgress is how far one person is in a Campaign, as their Home shows it; staff's roster and the
// Class grid show the same, with every Course named.
type CampaignProgress struct {
	// Portfolio is submitted or released on Class progress for eligible reviewers only.
	// It is independent of Course completion and carries no assessment content.
	Portfolio string `json:"portfolio,omitempty"`
	// ID is the Campaign's Assignment.
	ID int64 `json:"id"`
	// StepsDone, Steps, Waiting and Status are as on MyAssignment.
	StepsDone int            `json:"stepsDone"`
	Steps     []CampaignStep `json:"steps"`
	Waiting   string         `json:"waiting,omitempty"`
	Status    string         `json:"status,omitempty"`
	// PastDue is true once its due date has gone by and not every Course counts.
	PastDue bool `json:"pastDue"`
	// OpensLater distinguishes a future window from an elapsed one using Guildhall's local day.
	OpensLater bool `json:"opensLater,omitempty"`
	// Receipt is the person's completion receipt, once kept: Status then reads passed and nothing is past due.
	Receipt *CampaignReceipt `json:"receipt,omitempty"`
}

// ClassCampaign is a Campaign naming a Class, as a column of its grid.
type ClassCampaign struct {
	ID       int64          `json:"id"`
	Title    string         `json:"title"`
	Steps    []CampaignStep `json:"steps"`
	OpensOn  string         `json:"opensOn"`
	ClosesOn string         `json:"closesOn"`
	DueOn    string         `json:"dueOn"`
	Open     bool           `json:"open"`
}

// AssignedClass is one Class an Assignment names.
type AssignedClass struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// AssignmentUnit is one Range Unit of an assigned Course, or the assigned Blueprint itself.
type AssignmentUnit struct {
	// Kind is range for a Range Unit or a Blueprint; page, knowledge_check, quiz or publisher for an activity, which
	// launches no Range and has no Blueprint, Rank or XP.
	Kind string `json:"kind"`
	// Key is the unit's key (a publisher's AU's ID); empty for a Blueprint.
	Key   string `json:"key,omitempty"`
	Title string `json:"title"`
	// Blueprint is the name of the Blueprint it launches.
	Blueprint string `json:"blueprint"`
	// Rank is that Blueprint's Approved version's; empty once it is retired.
	Rank string `json:"rank"`
	// XP is what passing it earns; 0 for a Blueprint, which is not graded.
	XP int `json:"xp"`
	// Counted is true when the unit counts toward passing the Course, as the standing counts it: false for
	// a supplementary activity of an Exam or a CTF, and for a Blueprint. Only on the Assignments read.
	Counted bool `json:"counted"`
}

// Created names what a request made.
type Created struct {
	ID int64 `json:"id"`
}

// AssignedPerson is one person an Assignment reaches, with how far they are.
type AssignedPerson struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Avatar string `json:"avatar"`
	// Direct is true when the Assignment names the person; false when it reaches them only through a Class.
	Direct bool `json:"direct"`
	// Status is passed, in_progress, or not_started for a Course; launched or not_started for a Blueprint.
	Status string `json:"status"`
	// UnitsPassed is how many of the Course's Units the person satisfied, as CourseStanding counts them.
	UnitsPassed int `json:"unitsPassed"`
	Units       int `json:"units"`
	// Version is the Course version their standing measures (an Exam sitting's own), which Units counts the units of.
	Version int32 `json:"version,omitempty"`
	// DoneAt is when the person passed the Course, or last launched the Blueprint since it was assigned.
	DoneAt *time.Time `json:"doneAt,omitempty"`
	// PastDue is true once the due date has gone by and the person has not passed the Course or launched the Blueprint.
	PastDue bool `json:"pastDue"`
	// ExamState is the person's sitting of an Exam through it, as ExamTake.State; empty for other Assignments.
	ExamState string `json:"examState,omitempty"`
	// Campaign is how far a member is in a Campaign, as their Home shows it; absent for other Assignments.
	Campaign *CampaignProgress `json:"campaign,omitempty"`
	// Ranges are the person's Ranges of it now: of the Range Units of its Courses, or of the Blueprint.
	Ranges []AssignedRange `json:"ranges"`
}

// AssignedRange is one Range a person holds, as the page of their Assignment or Class shows it.
type AssignedRange struct {
	ID int64 `json:"id"`
	// State is a Range's state, as Range.State.
	State string `json:"state"`
	// Title is its Range Unit's, or its Range design's name when it was launched by itself.
	Title string `json:"title"`
	// EndsAt is when Guildhall destroys it; absent while Range Lifetime is off.
	EndsAt *time.Time `json:"endsAt,omitempty"`
	// Yours is true when the viewer may open it, read its deploy log and destroy it.
	Yours bool `json:"yours"`
}

// AssignmentRequest creates or changes an Assignment.
type AssignmentRequest struct {
	// Kind is course or blueprint, Slug naming an Approved one; or campaign, which stays one.
	Kind      string  `json:"kind"`
	Slug      string  `json:"slug"`
	PersonIDs []int64 `json:"personIds"`
	ClassIDs  []int64 `json:"classIds"`
	// OpensOn, ClosesOn, and DueOn are days as YYYY-MM-DD, or empty.
	OpensOn  string `json:"opensOn"`
	ClosesOn string `json:"closesOn"`
	DueOn    string `json:"dueOn"`
	// Title, Goal, and Courses make a Campaign: its own title, what the Class works toward, and at least two live
	// Courses or CTFs by slug, in order. A Campaign goes to exactly one Class and no one by name. A change of it names the
	// same Class and the same Courses, with new ones only after the last, and none once someone completed it. Other kinds
	// ignore them.
	Title   string   `json:"title,omitempty"`
	Goal    string   `json:"goal,omitempty"`
	Courses []string `json:"courses,omitempty"`
}

// ScoreboardSwitch switches a CTF's Scoreboard on or off, for every version.
type ScoreboardSwitch struct {
	On bool `json:"on"`
}

// Scoreboard ranks the people on one Assignment of a CTF: by total points from each person's best Attempt at each
// Range Unit while the Assignment holds, ties broken by who reached their total first. Only those on it and staff see it.
type Scoreboard struct {
	AssignmentID int64 `json:"assignmentId"`
	// Classes are the names of the Classes the Assignment names; empty when it names only people.
	Classes  []string `json:"classes"`
	OpensOn  string   `json:"opensOn"`
	ClosesOn string   `json:"closesOn"`
	// CreatedAt is when the Assignment was made. Only Attempts made while it holds count: from its open day, or
	// from CreatedAt when it has none, to the end of its close day.
	CreatedAt time.Time `json:"createdAt"`
	// Total is the most points one can score: every Check of every Range Unit.
	Total   int          `json:"total"`
	Entries []ScoreEntry `json:"entries"`
}

// ScoreEntry is one person's place on a Scoreboard.
type ScoreEntry struct {
	// Rank is the place, from 1; people with no points share the last.
	Rank int `json:"rank"`
	// Name is what the person goes by, their email before the @, with a number when others here go by it too.
	Name string `json:"name"`
	// Email is the address, to staff only.
	Email string `json:"email,omitempty"`
	// Avatar is the picture they show, their pick or not.
	Avatar string `json:"avatar"`
	Points int    `json:"points"`
	// At is when the person reached their points: the first Attempt that scored the best of the last unit they
	// improved. Absent with no points.
	At *time.Time `json:"at,omitempty"`
	// You is true on the entry of the person asking.
	You bool `json:"you"`
	// Sources are, to staff only, the Attempt each Range Unit's points come from, by unit key.
	Sources []ScoreSource `json:"sources,omitempty"`
}

// ScoreSource is the Attempt a Scoreboard entry takes a Range Unit's points from.
type ScoreSource struct {
	Unit      string `json:"unit"`
	AttemptID int64  `json:"attemptId"`
	Points    int    `json:"points"`
}

// HomeCourse lets Home match saved versions to the Courses still visible to the learner.
// A local bookmark never grants access or changes a Course standing.
type HomeCourse struct {
	// Discovery details only for open steps. Minutes count known Range estimates.
	Goal      string   `json:"goal,omitempty"`
	Minutes   int      `json:"minutes,omitempty"`
	Equipment string   `json:"equipment,omitempty"`
	Topics    []string `json:"topics,omitempty"`

	Version     int32  `json:"version,omitempty"`
	Style       string `json:"style,omitempty"`
	Independent bool   `json:"independent,omitempty"`
	Open        bool   `json:"open,omitempty"`
	Public      bool   `json:"public,omitempty"`

	Next   *Continue `json:"next,omitempty"`
	Order  int       `json:"order,omitempty"`
	Banner bool      `json:"banner,omitempty"`
	// PathTags carries the ordering tags of open Public Courses only.
	PathTags []string `json:"pathTags,omitempty"`
	ID       int64    `json:"id"`
	Slug     string   `json:"slug"`
	Title    string   `json:"title"`
	Status   string   `json:"status"`
}

// Home gives a learner their next Unit, assignments, Classes and cards due for review.
type Home struct {
	Courses []HomeCourse `json:"courses,omitempty"`
	// Continue is absent when nothing can be launched today.
	Continue *Continue      `json:"continue,omitempty"`
	Assigned []MyAssignment `json:"assigned"`
	// Classes lists the names of Classes the person learns in, in alphabetical order.
	Classes []string `json:"classes,omitempty"`
	// Today is Guildhall's local day, YYYY-MM-DD, the day Open and PastDue are reckoned on.
	Today string `json:"today"`
	// Cards are the flashcards that come again by now, by unit, the most first; absent when none does.
	Cards []DueCards `json:"cards,omitempty"`
}

// DueCards is how many flashcards of a unit the person has seen before and that come again by now.
type DueCards struct {
	Course      string `json:"course"`
	Version     int64  `json:"version"`
	Style       string `json:"style"`
	CourseTitle string `json:"courseTitle"`
	Unit        string `json:"unit"`
	Title       string `json:"title"`
	Count       int    `json:"count"`
}

// Continue is the Unit Home offers: the one last worked on, if not passed, or else the next one, in a Course
// worked on or assigned. Only a unit that can be launched today is offered.
type Continue struct {
	// Course is the Course's slug; Unit the unit's key, of Kind. AU is the index of an activity's AU, which the Course
	// player launches; absent for a Range Unit, which launches from its own page.
	Course string `json:"course"`
	// Version is the Course version the unit is of: a link to it carries it, and the page it leads to launches nothing
	// of another version.
	Version     int64  `json:"version"`
	CourseTitle string `json:"courseTitle"`
	Unit        string `json:"unit"`
	Kind        string `json:"kind"`
	AU          *int   `json:"au,omitempty"`
	Title       string `json:"title"`
	// Rank is that of the Blueprint version the unit launches; XP what passing it earns.
	Rank string `json:"rank"`
	XP   int    `json:"xp"`
	// Started is true when this is the unit the person last launched or submitted.
	Started bool `json:"started"`
	// Units and UnitsPassed count required Units on the offered version when its standing is available.
	Units       *int `json:"units,omitempty"`
	UnitsPassed *int `json:"unitsPassed,omitempty"`
}

// MyAssignment is an Assignment that reaches the person asking, as their Home shows it: never who else is on it.
type MyAssignment struct {
	Release       int64            `json:"release,omitempty"`
	Sources       []LearningSource `json:"sources,omitempty"`
	Portfolio     string           `json:"portfolio,omitempty"`
	ClosesAt      *time.Time       `json:"closesAt,omitempty"`
	ActiveSitting bool             `json:"activeSitting,omitempty"`
	Next          *Continue        `json:"next,omitempty"`

	ID int64 `json:"id"`
	// Kind is course, blueprint or campaign. Slug names a Course or Blueprint across its versions.
	Kind  string           `json:"kind"`
	Slug  string           `json:"slug"`
	Title string           `json:"title"`
	Style string           `json:"style"`
	Units []AssignmentUnit `json:"units"`
	// OpensOn, ClosesOn, and DueOn are days as YYYY-MM-DD, empty when not set; Open is true when it holds today.
	OpensOn   string `json:"opensOn"`
	ClosesOn  string `json:"closesOn"`
	DueOn     string `json:"dueOn"`
	Open      bool   `json:"open"`
	CreatedBy string `json:"createdBy"`
	// UnitsPassed is how many of UnitsTotal the person satisfied, as CourseStanding counts them.
	UnitsPassed int `json:"unitsPassed"`
	UnitsTotal  int `json:"unitsTotal"`
	// PastDue is true once the due date has gone by and the person has not passed the Course or launched the Blueprint.
	PastDue bool `json:"pastDue"`
	// Status is the person's standing in a Course as CourseStanding says it (passed, in_progress or not_started); empty
	// for a Blueprint. A Campaign reads passed when every current Course counts.
	Status string `json:"status,omitempty"`
	// ExamState is where the person's sitting of an Exam stands, as ExamTake says it.
	ExamState string `json:"examState,omitempty"`
	// PassedAt is when the person passed the Course, once they did.
	PassedAt *time.Time `json:"passedAt,omitempty"`
	// Goal and Steps are a Campaign's, as on Assignment, with a locked Private Course left unnamed.
	Goal  string         `json:"goal,omitempty"`
	Steps []CampaignStep `json:"steps,omitempty"`
	// StepsDone is how many of a Campaign's Courses count for the person, in any order.
	StepsDone int `json:"stepsDone,omitempty"`
	// Waiting says why the Course a Campaign waits on does not count or cannot be opened: replaced by a new
	// version, or retired. It names Courses by position.
	Waiting string `json:"waiting,omitempty"`
	// Receipt is a Campaign's completion receipt for the person, once kept: Status reads passed, and Home
	// offers no Continue in it.
	Receipt *CampaignReceipt `json:"receipt,omitempty"`
}

// AUOutcomes is what a person's publisher AUs of one Course reported (GET /api/learn/courses/{slug}/outcomes): each
// AU's completion, success and scaled score apart, from its own statements. Withheld is set in an Exam, where nothing
// is shown.
type AUOutcomes struct {
	// Version is the Course version read: a page shows the results only on that version's outline.
	Version int64       `json:"version"`
	AUs     []AUOutcome `json:"aus"`
}

// AUOutcome is one AU's reported results: Completed once it sent completed; Passed its last passed (true) or failed
// (false), absent when it sent neither; Score its last scaled score, -1 to 1; At its last statement's time.
type AUOutcome struct {
	AU int `json:"au"`
	// Key is the AU's ID in cmi5.xml, the unit's Key on the outline: results are matched by it, never by index alone.
	Key       string     `json:"key"`
	Completed bool       `json:"completed"`
	Passed    *bool      `json:"passed,omitempty"`
	Score     *float64   `json:"score,omitempty"`
	At        *time.Time `json:"at,omitempty"`
}

// RangeUnitLaunchRequest asks to launch a Range Unit's Range (POST /api/learn/courses/{slug}/units/{key}/launch). A
// launch naming another Course version or Blueprint version than the person reads now refuses with 409 (code changed)
// and asks Ludus for nothing, so a page left open across a new version of either never deploys what it did not preview.
type RangeUnitLaunchRequest struct {
	// Version is the Course version the page shows, whose Range Unit the person previewed.
	Version int64 `json:"version"`
	// Blueprint is the ID of the Blueprint version the page previewed for the unit.
	Blueprint int64 `json:"blueprint"`
}

// AULaunchRequest asks to launch one AU of a Course (POST /api/learn/courses/{slug}/aus/{index}/launch). Mode is
// Normal, Browse, or Review, for a read-only revisit; by default Normal, or Review once the AU is satisfied.
//
// Version and Unit are the Course version and unit (its Key) the page showing it read: when given, a launch of any
// other refuses with 409 (code changed) and launches nothing, so a page left open across a new version never opens
// another AU than the one it shows.
type AULaunchRequest struct {
	Mode    string `json:"mode,omitempty"`
	Version int64  `json:"version,omitempty"`
	Unit    string `json:"unit,omitempty"`
	// CookiesApart is the page's word, from trying it before any package ran, that this browser lets no script set a
	// __Host-Http- cookie. A publisher's AU on Guildhall's own host name launches only with it.
	CookiesApart bool `json:"cookiesApart,omitempty"`
}

// Launch is one launch of an AU in the person's registration of a Course version : active (at most one per
// registration) until its session or a later launch ends it.
type Launch struct {
	ID       int64  `json:"id"`
	CourseID int64  `json:"courseId"`
	AU       int    `json:"au"`
	Mode     string `json:"mode"`
	State    string `json:"state"`
	// URL is given once, in the answer to the launch of a publisher's AU: the single-use handoff on the launch's own
	// path of the publisher site, which the browser opens in a window of its own. LaunchMethod is the AU's
	// (AnyWindow or OwnWindow).
	URL          string `json:"url,omitempty"`
	LaunchMethod string `json:"launchMethod,omitempty"`
	// Attempt is the latest Submit made on the launch of a Range Unit's AU, as its person may see it: in an Exam
	// only that it was received.
	Attempt *Attempt `json:"attempt,omitempty"`
}

// AUView is one generated AU (page, knowledge check, quiz or Range Unit) as its page shows it, once its session
// started: what the learner data shows, never an answer, feedback before an
// answer, a Check or a credential. Every action on the launch answers with the view as it is then.
type AUView struct {
	Launch   int64 `json:"launch"`
	CourseID int64 `json:"courseId"`
	// Preview is the staff Preview this launch is in: nothing it records is anyone's, and a Range Unit's
	// result is simulated. Empty for a learner's launch.
	Preview string `json:"preview,omitempty"`
	AU      int    `json:"au"`
	// Mode is Normal or Review, which records nothing.
	Mode string `json:"mode"`
	// Open is false once the session is closed: the view is then read only, and the AU opens again with a new launch.
	Open   bool   `json:"open"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	MoveOn string `json:"moveOn"`
	// Page is the Markdown file of a page or a Range Unit's instructions, by its path in the Course, which its images
	// are relative to; Text is its Markdown.
	Page      string       `json:"page,omitempty"`
	Text      string       `json:"text,omitempty"`
	Media     []AUMedia    `json:"media,omitempty"`
	Questions []AUQuestion `json:"questions,omitempty"`
	// Sheet is set on a page made to be kept beside the keyboard.
	Sheet bool     `json:"sheet,omitempty"`
	Cards []AUCard `json:"cards,omitempty"`
	// PassMark is a quiz's share of the questions' weight that passes.
	PassMark float64 `json:"passMark,omitempty"`
	// Summary and Minutes are a Range Unit's own.
	Summary     string        `json:"summary,omitempty"`
	Minutes     int           `json:"minutes,omitempty"`
	Preferences AUPreferences `json:"preferences"`
	Saved       AUSaved       `json:"saved"`
}

// AUMedia is one audio or video file of a page: Kind audio or video, File and Captions served at the launch's file
// route, Transcript the transcript's Markdown.
type AUMedia struct {
	Kind       string `json:"kind"`
	File       string `json:"file"`
	Alt        string `json:"alt"`
	Captions   string `json:"captions,omitempty"`
	Transcript string `json:"transcript,omitempty"`
	// TranscriptPath is the transcript's path in the Course, which images in it are relative to.
	TranscriptPath string `json:"transcriptPath,omitempty"`
}

// AUCard is one flashcard and when its learner sees it again.
type AUCard struct {
	Key   string `json:"key"`
	Front string `json:"front"`
	Back  string `json:"back"`
	// Due is whether to show it now: it was not seen yet, or its time to come again is here. Next is that time, once
	// it was seen, and Missed whether they did not know it the last time.
	Due    bool       `json:"due"`
	Next   *time.Time `json:"next,omitempty"`
	Missed bool       `json:"missed,omitempty"`
}

// AUQuestion is one question as the learner sees it: its prompt and choices, a quiz's weight, never the answer. An
// ordering's choices are its steps by their text, in the alphabet's order, with keys that say nothing about the right one.
type AUQuestion struct {
	Key     string     `json:"key"`
	Kind    string     `json:"kind,omitempty"`
	Prompt  string     `json:"prompt"`
	Weight  int        `json:"weight,omitempty"`
	Choices []AUChoice `json:"choices"`
}

// AUChoice is one choice of a question.
type AUChoice struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// AUPreferences are the learner's cmi5 preferences, or the defaults: Language (such as en-US) and
// Audio (on or off).
type AUPreferences struct {
	Language string `json:"language"`
	Audio    string `json:"audio"`
}

// AUSaved is what the AU keeps in its registration: the person's responses, the feedback of a knowledge check's
// answered questions, whether the AU is completed and passed, and a quiz's last result.
type AUSaved struct {
	Responses map[string]string     `json:"responses"`
	Feedback  map[string]AUFeedback `json:"feedback,omitempty"`
	Completed bool                  `json:"completed"`
	Passed    bool                  `json:"passed"`
	Result    *AUResult             `json:"result,omitempty"`
	// Satisfied is whether the unit's moveOn rule is met in the registration: completion and a result are shown apart,
	// as a failed quiz can still be completed.
	Satisfied bool `json:"satisfied"`
}

// AUFeedback is a knowledge check's answer to one response: whether it was right, and what its Author says to it.
type AUFeedback struct {
	// Response is what the feedback answers.
	Response string `json:"response"`
	Correct  bool   `json:"correct"`
	Feedback string `json:"feedback,omitempty"`
}

// AUResult is a quiz's result: the share of weight right, whether it passed, and whether it
// was recorded in this session (a new attempt needs a new launch).
type AUResult struct {
	Score       float64 `json:"score"`
	Passed      bool    `json:"passed"`
	ThisSession bool    `json:"thisSession"`
	// Simulated: a Range Unit's result a local check or a staff Preview stood in for; no grader made it.
	Simulated bool `json:"simulated,omitempty"`
}

// Preview is an Author's Preview of a Course: the revision it plays, the Approved range configs its Range Units launch, and its activities. Nothing it records is anyone's.
type Preview struct {
	ID string `json:"id"`
	// ProjectID and Revision are what it plays.
	ProjectID  int64             `json:"projectId"`
	Revision   int32             `json:"revision"`
	Title      string            `json:"title"`
	Activities []PreviewActivity `json:"activities"`
	ExpiresAt  time.Time         `json:"expiresAt"`
}

// PreviewActivity is one AU of a Preview.
type PreviewActivity struct {
	Index  int    `json:"index"`
	Key    string `json:"key"`
	Kind   string `json:"kind"`
	Title  string `json:"title"`
	MoveOn string `json:"moveOn"`
}

// AUResponses answers questions of a knowledge check or a quiz (all of them, for a quiz), or saves a quiz's answers
// before it is submitted, by question key: the key of the choice, the text typed, or an ordering's keys in order, with
// commas between them.
type AUResponses struct {
	Responses map[string]string `json:"responses"`
}

// WrongAnswer is one wrong answer that people gave to a question of a Course, in any of its releases, without who:
// Response is a choice's key, an ordering's keys in the order given with commas between them, or a typed text in small
// letters with single spaces.
type WrongAnswer struct {
	Unit     string `json:"unit"`
	Question string `json:"question"`
	Response string `json:"response"`
	People   int    `json:"people"`
	Times    int    `json:"times"`
}

// LearnerReport is what a learner reported on a unit of a Course, without who. Note is their text: untrusted, and shown
// as text only.
type LearnerReport struct {
	ID       int64      `json:"id"`
	Unit     string     `json:"unit"`
	Title    string     `json:"title"`   // the unit's, in Version
	Version  int32      `json:"version"` // the Course's
	Kind     string     `json:"kind"`
	Note     string     `json:"note"`
	At       time.Time  `json:"at"`
	ClosedAt *time.Time `json:"closedAt,omitempty"`
	ClosedBy string     `json:"closedBy,omitempty"`
	Reason   string     `json:"reason,omitempty"`
}

// LearnerReports are a Course's: every open one, oldest first, and the 50 closed last.
type LearnerReports struct {
	Open   []LearnerReport `json:"open"`
	Closed []LearnerReport `json:"closed"`
}

// ReportClose closes one with a reason, up to 500 characters.
type ReportClose struct {
	Reason string `json:"reason"`
}

// AuditEvent is one event of the local administrative audit.
type AuditEvent struct {
	ID int64     `json:"id"`
	At time.Time `json:"at"` // UTC
	// Action is what happened, such as catalog.approve_course or access.denied.
	Action string `json:"action"`
	// Principal is the person's email or Guildhall for automatic Range work. A refused sign-in has the email typed.
	// It is empty when no principal is known.
	Principal string `json:"principal"`
	// Target is what it was done to, kind:value (course:12, person:a@example.com, route:POST /api/...), or a kind alone.
	Target string `json:"target"`
	// Outcome is ok, denied or failed.
	Outcome string `json:"outcome"`
	// Correlation links the request (X-Request-Id) or sweep to its events; of a refusal counted more than once, the first.
	// A Range observation outside a destroy gets its own ID.
	Correlation string `json:"correlation"`
	// Range requests and observations can name the owner and, once allocated, the Ludus Range ID.
	// Only destroys have a reason, one of owner, instructor, admin, owner_left_queue,
	// instructor_left_queue, admin_left_queue, lifetime,
	// ludus_user_removed, or person_deleted. Observations carry the initiating reason. Of a Ludus server an
	// Admin gave up: ludus_server_answered when it still answered then, else ludus_server_silent. An Exam's sign-off
	// has one too, when the person could read the answers.
	OwnerID      int64  `json:"ownerId,omitempty"`
	LudusRangeID string `json:"ludusRangeId,omitempty"`
	Reason       string `json:"reason,omitempty"`
	// Who, What, To and Why say the same in words, with the names of today. Each is empty when it adds nothing.
	Who  string `json:"who,omitempty"`
	What string `json:"what"`
	To   string `json:"to,omitempty"`
	Why  string `json:"why,omitempty"`
	// Times is how often the same refusal came within the hour, and Last when it last did; only when more than once.
	Times int32      `json:"times,omitempty"`
	Last  *time.Time `json:"last,omitempty"`
}

// AuditPage is one page of the audit, newest first.
type AuditPage struct {
	Events []AuditEvent `json:"events"`
	// Next is the before= of the next page; 0 when this page is the last.
	Next int64 `json:"next"`
	// Oldest is the time of the oldest event of something done that is still kept. Once
	// the audit is full, whoever has the most events has lost some that are newer. Null when none is.
	Oldest *time.Time `json:"oldest"`
}

// AuditOverview is the shape of what a search of the audit finds (GET /api/audit/overview): how many events, when, and how
// many each filter would leave while the others stay as they are.
type AuditOverview struct {
	Total int       `json:"total"`
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
	// Step is how many seconds a bar is long. Bars has each of them, also those without an event.
	Step     int          `json:"step"`
	Bars     []AuditBar   `json:"bars"`
	Outcomes []AuditCount `json:"outcomes"`
	Kinds    []AuditCount `json:"kinds"`  // key and a dot are the action= of its events
	People   []AuditCount `json:"people"` // who did the most; key is their principal=
	// OtherPeople is how many more did some of it.
	OtherPeople int          `json:"otherPeople"`
	Meant       []AuditMeant `json:"meant"`
}

// AuditBar is the events that began in one step of time, by their outcome.
type AuditBar struct {
	At     time.Time `json:"at"`
	OK     int       `json:"ok"`
	Denied int       `json:"denied"`
	Failed int       `json:"failed"`
}

// AuditCount is how many events a filter would leave.
type AuditCount struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Events int    `json:"events"`
}

// AuditMeant is a word that stands nowhere in the audit, and what was looked for in its place.
type AuditMeant struct {
	Word string   `json:"word"`
	As   []string `json:"as"`
}

// CourseReport is the evidence behind one Course version's standing, for staff. People is the explicit
// denominator: on the version people take now, everyone taking the Course; on an earlier version, those who worked
// on it. Started and Satisfied count them as their standing on this version reads. Nothing here holds an answer.
type CourseReport struct {
	Version      int32         `json:"version"`
	Current      bool          `json:"current"`
	Units        int           `json:"units"`
	People       int           `json:"people"`
	Started      int           `json:"started"`
	Satisfied    int           `json:"satisfied"`
	Classes      []ClassReport `json:"classes"`
	Sessions     int           `json:"sessions"`
	Minutes      int           `json:"minutes"`
	LastActivity *time.Time    `json:"lastActivity,omitempty"`
	Scores       []UnitScore   `json:"scores"`
	// Quizzes are each quiz's submissions recorded on the version and the best scaled score of one, as a
	// percentage: never Range Attempts or points.
	Quizzes []QuizScore `json:"quizzes"`
}

// CourseMisses is what the people on a Course version get wrong, for staff: each Check and question someone tried, the
// one most of them have not got yet first. It names nobody and holds no answer. Classes are those with someone who
// tried one, to look at one alone. An Exam's work counts once it is signed off.
type CourseMisses struct {
	Classes []MissClass `json:"classes"`
	Rows    []Miss      `json:"rows"`
}

type MissClass struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Miss is one Check or question: Tried people were graded on it, and Missing of them never got it right.
type Miss struct {
	Unit      string `json:"unit"`
	UnitTitle string `json:"unitTitle"`
	Key       string `json:"key"`
	Check     bool   `json:"check"`
	// Text is what the Check asks to be done, or the question's prompt.
	Text string `json:"text"`
	// Practice is set on a question that counts toward nothing: a knowledge check's.
	Practice bool `json:"practice,omitempty"`
	Tried    int  `json:"tried"`
	Missing  int  `json:"missing"`
}

// ClassReport is one Class's share of a CourseReport; Class is "" for people in none. Who is in two counts in both.
type ClassReport struct {
	Class     string `json:"class"`
	People    int    `json:"people"`
	Started   int    `json:"started"`
	Satisfied int    `json:"satisfied"`
}

// QuizScore is one quiz of a version: its recorded submissions and the best scaled score of one, as a percentage.
type QuizScore struct {
	Key         string `json:"key"`
	Submissions int    `json:"submissions"`
	Best        int    `json:"best"`
}

// UnitScore is one Range Unit's graded Attempts outside Exams on a version, and the best points of one.
type UnitScore struct {
	Key      string `json:"key"`
	Attempts int    `json:"attempts"`
	Best     int    `json:"best"`
	Total    int    `json:"total"`
}

// Timeline is one person's events in one Course version, newest first, a page at a time: launches and their sessions,
// Attempts, Reviews and the xAPI statements of their registrations. Next is the before of the next page, "" on the last.
type Timeline struct {
	// Version is the version this Timeline is of; Titles maps each event's Unit to its title in that version.
	Version  int32             `json:"version"`
	Titles   map[string]string `json:"titles"`
	Standing CourseStanding    `json:"standing"`
	Events   []TimelineEvent   `json:"events"`
	Next     string            `json:"next,omitempty"`
}

// TimelineEvent is one event of a Timeline. Kind is launch, attempt, review or statement. Unit is the unit's key, or the
// AU's title when it has none. A launch has its mode, state, cmi5 session and how long it lasted, and the Attempt bound
// to it. A statement has its verb, session, scaled score, success, completion and duration, and Class: au, block or
// course (a cmi5 defined statement on one), fact (Guildhall's scored result of a Range Unit) or interaction (an AU's own
// activity). Nothing holds an answer, a response or a Check's output.
type TimelineEvent struct {
	Key        string    `json:"key"`
	At         time.Time `json:"at"`
	Kind       string    `json:"kind"`
	Unit       string    `json:"unit,omitempty"`
	Sitting    int64     `json:"sitting,omitempty"`
	LaunchID   int64     `json:"launchId,omitempty"`
	AttemptID  int64     `json:"attemptId,omitempty"`
	State      string    `json:"state,omitempty"`
	Session    string    `json:"session,omitempty"`
	Seconds    *int      `json:"seconds,omitempty"`
	Points     *int      `json:"points,omitempty"`
	Total      int       `json:"total,omitempty"`
	Passed     *bool     `json:"passed,omitempty"`
	Verb       string    `json:"verb,omitempty"`
	Class      string    `json:"class,omitempty"`
	Score      *float64  `json:"score,omitempty"`
	Completion *bool     `json:"completion,omitempty"`
	Duration   string    `json:"duration,omitempty"`
}

// ServiceHealth is the Admin page Health, for Admins: each service Guildhall depends on, and the work
// waiting on them. Names come from fixed lists and every number is a total, so nothing grows with the data.
type ServiceHealth struct {
	CheckedAt time.Time      `json:"checkedAt"`
	Services  []ServiceCheck `json:"services"`
	Work      []WorkCheck    `json:"work"`
}

// ServiceCheck is one service's state.
type ServiceCheck struct {
	Name string `json:"name"`
	// State is ok, degraded (it answers, but a part or a scope is wrong) or down (it does not answer, or answers an
	// error).
	State string `json:"state"`
	// Value is a short reading for the right of the row.
	Value    string `json:"value"`
	Detail   string `json:"detail"`
	Recovery string `json:"recovery"`
}

// WorkCheck is one kind of background work: what waits, how long the oldest has waited, and what failed.
type WorkCheck struct {
	Name string `json:"name"`
	// State is ok, degraded (something failed, is held or waits too long) or down (it cannot be read).
	State string `json:"state"`
	// Counts are totals under fixed names, in order.
	Counts []WorkCount `json:"counts"`
	// OldestSeconds is how long the oldest waiting item has waited; 0 when none waits.
	OldestSeconds int64  `json:"oldestSeconds"`
	Detail        string `json:"detail"`
	Recovery      string `json:"recovery"`
	// Action is the safe recovery action an Admin may run: POST /api/health/{action}. Empty when none.
	Action string `json:"action"`
}

// WorkCount is one total of a WorkCheck.
type WorkCount struct {
	Name  string `json:"name"`
	Value int64  `json:"value"`
}

// HealthAction is what a recovery action queued.
type HealthAction struct {
	Queued int `json:"queued"`
}

// PersonImpact is what removing a person would take with it: the counts of their Attempts, signed Exam records,
// Reviews, registrations and launches, and whether they have an xAPI actor; and Held, every table that holds history
// of them (any table with a foreign key to people but the ephemeral ones, such as logins), by name. Retained is true
// when Held names any: Guildhall then refuses the removal and keeps the person, since learning records stay until an
// Admin erases them. Disable is how to offboard them.
type PersonImpact struct {
	Held          []string `json:"held"`
	Attempts      int      `json:"attempts"`
	ExamRecords   int      `json:"examRecords"`
	Reviews       int      `json:"reviews"`
	Registrations int      `json:"registrations"`
	Launches      int      `json:"launches"`
	Actor         bool     `json:"actor"`
	Retained      bool     `json:"retained"`
	// What stays when they are erased, without their name: the saves and releases they made or approved in the Forge, the
	// Assignments they made, and the Exam results of others they signed off.
	Revisions   int `json:"revisions"`
	Releases    int `json:"releases"`
	Assignments int `json:"assignments"`
	SignOffs    int `json:"signOffs"`
	// EraseWaits is why they cannot be erased now, empty when they can.
	EraseWaits string `json:"eraseWaits"`
}

// EraseRequest erases a person for good. Email is theirs, typed to confirm it.
type EraseRequest struct {
	Email string `json:"email"`
}

// RecordFilters are the bounds of a records export, as the request gave them: one person, a Course by slug or one
// version of it, and a time range [since, until). Each is optional in the results export; the statements export
// needs a person.
type RecordFilters struct {
	Person  int64      `json:"person,omitempty"`
	Course  string     `json:"course,omitempty"`
	Version int64      `json:"version,omitempty"`
	Since   *time.Time `json:"since,omitempty"`
	Until   *time.Time `json:"until,omitempty"`
}

// RecordExportRequest starts an export: Kind results (any filters) or statements (a person, and a version
// rather than a Course).
type RecordExportRequest struct {
	Kind    string        `json:"kind"`
	Filters RecordFilters `json:"filters"`
}

// RecordExport is an export an Admin started. Every item it gives is fixed when it starts, read in one
// database snapshot so Counts, Total and the order of the items never
// change while it is read, and a page asked again is the same page. It is kept until Expires, a day after Created.
// Counts are its items by kind (results) or by class (statements).
type RecordExport struct {
	ID      int64          `json:"id"`
	Kind    string         `json:"kind"`
	Filters RecordFilters  `json:"filters"`
	Counts  map[string]int `json:"counts"`
	Total   int            `json:"total"`
	Created time.Time      `json:"created"`
	Expires time.Time      `json:"expires"`
}

// RecordExportPage is a page of an export: at most limit items after the item numbered by after (0 for the first
// page). Items are ResultRows in a results export and ExportedStatements in a statements export, each numbered by
// Seq from 1. Next is the after of the next page, 0 on the last, where Complete is true.
type RecordExportPage struct {
	Export   RecordExport      `json:"export"`
	Items    []json.RawMessage `json:"items" tstype:"(ResultRow | ExportedStatement)[]"`
	Next     int               `json:"next,omitempty"`
	Complete bool              `json:"complete"`
}

// ResultRow is one item of a results export. Kind is attempt, exam_record (an Instructor's signed result) or standing (a
// registration's moveOn standing: Satisfied, and how many AUs are, at At, its last change). State is grading or graded
// for an Attempt, signed for an Exam record, and satisfied or not_satisfied for a standing. Sitting is the Assignment of
// an Exam's sitting, 0 for none. Never an answer, a note or an email.
// Kind campaign_receipt is a Campaign's completion receipt, State completed: Campaign
// identifies it by ID, Courses lists its slugs in order, VersionIDs and Versions give the exact versions
// it was completed on, and At when it was first verified; Course, VersionID and Version are empty.
type ResultRow struct {
	Seq          int       `json:"seq"`
	Kind         string    `json:"kind"`
	ID           int64     `json:"id"`
	Person       int64     `json:"person"`
	Course       string    `json:"course"`
	VersionID    int64     `json:"versionId"`
	Version      int       `json:"version"`
	Unit         string    `json:"unit,omitempty"`
	Registration string    `json:"registration,omitempty"`
	At           time.Time `json:"at"`
	State        string    `json:"state"`
	Points       int       `json:"points"`
	Total        int       `json:"total"`
	Passed       bool      `json:"passed"`
	Satisfied    bool      `json:"satisfied,omitempty"`
	AUs          int       `json:"aus,omitempty"`
	Sitting      int64     `json:"sitting,omitempty"`
	Campaign     int64     `json:"campaign,omitempty"`
	Courses      []string  `json:"courses,omitempty"`
	VersionIDs   []int64   `json:"versionIds,omitempty"`
	Versions     []int     `json:"versions,omitempty"`
}

// ExportedStatement is one item of a statements export: a statement of the person's registrations, with its Class as in
// a TimelineEvent (fact, au, course, block or interaction). Statement is the statement byte for byte as Guildhall keeps it,
// as a JSON string.
type ExportedStatement struct {
	Seq          int    `json:"seq"`
	ID           string `json:"id,omitempty"`
	Class        string `json:"class"`
	VersionID    int64  `json:"versionId"`
	Registration string `json:"registration,omitempty"`
	Unit         string `json:"unit,omitempty"`
	Statement    string `json:"statement,omitempty"`
}

// ActorMap is one page of the identity map, its own export and audit: each person's ID as the other exports
// name them, their email, and the xAPI actor their statements carry, absent when they never launched an
// activity. Next is the after of the next page; Complete is true on the last.
type ActorMap struct {
	People   []ActorEntry `json:"people"`
	Next     string       `json:"next,omitempty"`
	Complete bool         `json:"complete"`
}

// ActorEntry is one person of an ActorMap.
type ActorEntry struct {
	Person   int64      `json:"person"`
	Email    string     `json:"email"`
	Disabled bool       `json:"disabled"`
	Actor    *XAPIAgent `json:"actor,omitempty"`
}

// XAPIAgent is an xAPI Agent identified by an account.
type XAPIAgent struct {
	HomePage string `json:"homePage"`
	Name     string `json:"name"`
}

// Forge is what the Forge's first page shows.
type Forge struct {
	Projects []Project `json:"projects"`
	Sources  []Source  `json:"sources"`
	// SecondPerson is the setting: a release needs someone who did not make it.
	SecondPerson bool `json:"secondPerson"`
}

// Project is one Course or Range design, once in any list, with its releases inside.
type Project struct {
	Banner bool   `json:"banner,omitempty"`
	ID     int64  `json:"id"`
	Kind   string `json:"kind"` // course or design
	Slug   string `json:"slug"` // its folder's name
	Title  string `json:"title"`
	// SourceID is the linked repository it comes from: it is read-only here. 0 for none.
	SourceID int64     `json:"sourceId"`
	Revision int32     `json:"revision"` // the newest
	SavedBy  string    `json:"savedBy"`
	SavedAt  time.Time `json:"savedAt"`
	// SavedByKey says that it was saved with an API key: by their agent or script.
	SavedByKey bool `json:"savedByKey"`
	// ReleaseID is its newest release, in any State, of revision ReleaseRevision; 0 for none.
	ReleaseID       int64  `json:"releaseId"`
	State           string `json:"state"`
	Number          int32  `json:"number"`
	ReleaseRevision int32  `json:"releaseRevision"`
	// Live is the number of the release people get now, 0 for none.
	Live int32 `json:"live"`
	// Testing says that a test run of its newest release is going on.
	Testing bool `json:"testing"`
	// Waits says that its newest release waits for whoever asks: to review, or their own, sent back or not live yet.
	Waits bool `json:"waits"`
	// Reports counts what learners reported on the Course that is still open.
	Reports int32 `json:"reports"`
	// Design is what the list of Range designs says of one; only that list has it, and only where its range config reads.
	Design *DesignCard `json:"design,omitempty"`
}

// DesignCard is a Range design in the list: its art, what one Range of it takes, and how many published Courses and
// Scenarios start from it. They are those of the release people get, else of the newest one, else of the draft.
type DesignCard struct {
	BlueprintID int64    `json:"blueprintId,omitempty"`
	Banner      bool     `json:"banner,omitempty"`
	Tags        []string `json:"tags"`
	Templates   []string `json:"templates"`
	VMs         int      `json:"vms"`
	RAM         float64  `json:"ram"`
	Courses     int32    `json:"courses"`
	Scenarios   int32    `json:"scenarios"`
	// By is who saved it last, while they have an account.
	By *OrgFace `json:"by,omitempty"`
}

// ProjectDetail is a project's page.
type ProjectDetail struct {
	// LearnerView describes a valid authored revision as a new learner would see it. No launch IDs, answers or Checks.
	// Its banner belongs to the project revision. LivePublic describes the published release separately from this draft.
	LearnerView *LearnCourse  `json:"learnerView,omitempty"`
	LivePublic  bool          `json:"livePublic"`
	Project     Project       `json:"project"`
	Source      *Source       `json:"source"`
	Files       []ProjectFile `json:"files"`    // of the newest revision
	Problems    []Problem     `json:"problems"` // what Check found in it; empty when it can be released
	Warnings    []string      `json:"warnings"` // what Check says that stops nothing
	Releases    []Release     `json:"releases"` // newest first
	Bytes       int64         `json:"bytes"`    // what its revisions take
	// Keys are those any revision or release of a Course has, and Released those a release had: a unit's, and under it
	// unit/check, unit/question and unit/question/choice. A new thing takes none of them, as records are kept by key.
	Keys     []string `json:"keys"`
	Released []string `json:"released"`
	// Units are those of the release that is on its way, for a comment on one; empty without one.
	Units []ReviewUnit `json:"units"`
	// Comments are what reviewers said when they sent a release back, the newest release's first.
	Comments       []ReviewComment `json:"comments"`
	CommentChanges int64           `json:"commentChanges"` // grows with everything that happens to them
	// TestUnits counts what a release of the newest revision has to show on a real Range: the Range Units of a Course, or
	// the one Range design. TestRAMGB is the most RAM one of those Ranges takes, 0 when that is not known.
	TestUnits int     `json:"testUnits"`
	TestRAMGB float64 `json:"testRamGB"`
	// Exam says that its Course is an Exam, which is only ever assigned.
	Exam bool `json:"exam"`
	// SecondPerson is the setting, and Approvers those who could then approve what the person asking makes of the newest
	// revision, but for the code it may bring.
	SecondPerson bool     `json:"secondPerson"`
	Approvers    []string `json:"approvers"`
}

type ReviewUnit struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

type Revision struct {
	Number int32     `json:"number"`
	By     string    `json:"by"`
	ByKey  bool      `json:"byKey"` // with an API key: their agent or script did
	Note   string    `json:"note"`
	Commit string    `json:"commit"` // the Git commit it was pulled at
	At     time.Time `json:"at"`
	Before int32     `json:"before"` // the number of the one before it, which may have been cleared; 0 is none
}

// Cleared is what clearing the old revisions of a project removed.
type Cleared struct {
	Revisions int   `json:"revisions"`
	Bytes     int64 `json:"bytes"`
}

type ProjectFile struct {
	Path   string `json:"path"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
}

// Problem is what Check found, in the file Path at Line when known: the first problem of a Course's settings and of each
// of its units, or the first of a Range design.
type Problem struct {
	Path    string `json:"path"`
	Line    int    `json:"line"`
	Message string `json:"message"`
	// Unit is the Course's unit it is in, by key (by number when it has none), or the Range design's VM. Field is the
	// field's path in the file's YAML, counted from 0, such as units/2/questions/0/prompt. Empty when not known.
	Unit  string `json:"unit,omitempty"`
	Field string `json:"field,omitempty"`
	// Needs is the Range design to publish first; the rest of that Range Unit is checked once it is.
	Needs string `json:"needs,omitempty"`
}

// ProjectCreate makes a project: a course, ctf, exam or design.
type ProjectCreate struct {
	Template string `json:"template,omitempty"`
	Kind     string `json:"kind"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
}

// ProjectSave writes and deletes files of a project. Base is the revision it was made from: a newer one by someone
// else refuses it (409, code moved).
type ProjectSave struct {
	Base    int32             `json:"base"`
	Note    string            `json:"note"`
	Files   map[string][]byte `json:"files" tstype:"{ [path: string]: string }"` // base64
	Deleted []string          `json:"deleted"`
}

// ProjectRevision names a revision: the newest for a release, the one to bring back for a restore.
type ProjectRevision struct {
	Base     int32 `json:"base"`
	Revision int32 `json:"revision"`
}

// Imported is what an archive or a repository brought to one project. New is false when it held the same already.
type Imported struct {
	ProjectID int64  `json:"projectId"`
	Kind      string `json:"kind"`
	Slug      string `json:"slug"`
	Revision  int32  `json:"revision"`
	New       bool   `json:"new"`
}

// FileChange is a file that differs between two revisions; Before or After is nil when it was not there.
type FileChange struct {
	Path   string    `json:"path"`
	Before *FileText `json:"before"`
	After  *FileText `json:"after"`
}

type FileText struct {
	Text   string `json:"text"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
	// Hidden says why Text is not given: the file is not text, or too large.
	Hidden string `json:"hidden"`
}

// Release is one fixed version of a project. Its content never changes.
type Release struct {
	Reviewer    string `json:"reviewer,omitempty"` // Optional Forge queue recipient. Does not grant approval rights.
	ID          int64  `json:"id"`
	ProjectID   int64  `json:"projectId"`
	Kind        string `json:"kind"`
	Slug        string `json:"slug"`
	Revision    int32  `json:"revision"`
	Number      int32  `json:"number"`
	CourseID    int64  `json:"courseId"`
	BlueprintID int64  `json:"blueprintId"`
	// Digest is of all that is approved: an approval names it.
	Digest string `json:"digest"`
	// State is testing, review, approved (it goes live once Ludus holds what it needs), published, returned, or
	// replaced by a newer one before it was approved. In a project's list one that was live is past, or retired.
	State       string     `json:"state"`
	Note        string     `json:"note"`
	SubmittedBy string     `json:"submittedBy"`
	CreatedAt   time.Time  `json:"createdAt"`
	PublishedAt *time.Time `json:"publishedAt"`
	ApprovedBy  string     `json:"approvedBy"`
	Rank        string     `json:"rank"`
	// Reason is why it was approved without passed test runs, or sent back.
	Reason string `json:"reason"`
	// Problem is why an approved release is not live yet.
	Problem string `json:"problem"`
	// TriesAt is when Guildhall tries again to make it live.
	TriesAt *time.Time `json:"triesAt"`
	// Exports says that it has a package for another LMS. Only in a project's list.
	Exports bool `json:"exports,omitempty"`

	// The rest is empty once it is published or out of the way.

	// Since is the revision of the release that is live, which the reviewer compares with; 0 for none.
	Since int32 `json:"since"`
	// Code is what it would newly run on the Ludus host, which only an Admin approves. CodeBy let it in for a test run.
	Code   []string `json:"code"`
	CodeBy string   `json:"codeBy"`
	// Replaces names each piece of it whose name live designs use too, with those designs: Ludus holds one of a name.
	Replaces []string `json:"replaces"`
	// Warnings are what the approver should know of what it does on the Ludus server and what no test run proved.
	Warnings []string `json:"warnings"`
	// Stops are the Scenarios on the release that is live, which stop being available once this one is published.
	Stops []ReleaseStop `json:"stops"`
	// Untested says what its test runs did not show; empty when they passed.
	Untested string    `json:"untested"`
	Tests    []TestRun `json:"tests"`
	// Makers made what it holds, so with the second person on none of them approves it.
	Makers []string `json:"makers"`
	// WhyNot says why the person asking may not approve it; empty when they may. Approvers are those who may.
	WhyNot    string   `json:"whyNot"`
	Approvers []string `json:"approvers"`
}

// ReleaseStop is a Scenario that a new release makes unavailable until somebody makes a revision of it. Waiting counts its
// Simulations that did not end, which can start no Range then. Trains says that the training of a Work Role has it.
type ReleaseStop struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Waiting int32  `json:"waiting"`
	Trains  bool   `json:"trains"`
}

// ProjectProgress is what tells a project's page that it shows an old one: the project as the lists have it, and the
// problem and test runs of its newest release.
type ProjectProgress struct {
	Project Project   `json:"project"`
	Problem string    `json:"problem"`
	Tests   []TestRun `json:"tests"`
	// CommentChanges is ProjectDetail's.
	CommentChanges int64 `json:"commentChanges"`
}

// TestRun is the newest test run of one Range Unit of a release: Untouched is the grading right after the deploy, when
// every Check must fail, Solved the one after the Author's solution. A Range design's, its one test deploy, has no Unit
// and no Checks.
type TestRun struct {
	ID          int64         `json:"id"`
	Unit        string        `json:"unit"`
	Mine        bool          `json:"mine"`        // the person asking started it, or is an Admin: they do its solution and have it graded
	RangeID     int64         `json:"rangeId"`     // 0 when it is not theirs, or gone
	RangeNumber int           `json:"rangeNumber"` // what people see that Range called; 0 while it has none yet
	RangeEnds   *time.Time    `json:"rangeEnds"`   // when that Range goes by itself
	By          string        `json:"by"`
	State       string        `json:"state"` // launching, grading, solve, passed or failed
	Untouched   []CheckResult `json:"untouched"`
	Solved      []CheckResult `json:"solved"`
	Problem     string        `json:"problem"` // why it failed, when no Check says it
	Counts      bool          `json:"counts"`  // it is the newest that finished, which the approval goes by
	At          time.Time     `json:"at"`
}

// HostCode refuses (409) to bring back a Range design whose code Ludus no longer holds, until an Admin confirms by Digest
// that all of Installs goes onto the Ludus host.
type HostCode struct {
	Error    string   `json:"error"`
	Code     string   `json:"code"` // host_code
	Digest   string   `json:"digest"`
	Installs []string `json:"installs"`
}

// BringBack is the body of a bring-back; Digest is empty until HostCode asked for it.
type BringBack struct {
	Digest string `json:"digest"`
}

// ReleaseTest starts a test run: of Range Unit Unit of a Course, or of a Range design with a Workstation template.
type ReleaseTest struct {
	Unit        string `json:"unit"`
	Workstation string `json:"workstation"`
}

// ReleaseNote goes with a release sent to review, or sent back: then Comments go with it, up to 100.
type ReleaseNote struct {
	Reviewer string         `json:"reviewer,omitempty"` // Optional Forge queue recipient. Does not grant approval rights.
	Note     string         `json:"note"`
	Comments []ReviewRemark `json:"comments,omitempty"`
}

// ReviewRemark is a comment to send: on a unit, on a file or a line of it, or, with neither, on the release as a whole.
type ReviewRemark struct {
	Unit string `json:"unit"`
	Path string `json:"path"`
	Line int32  `json:"line"` // of the file in the release's revision; 0 for the whole file
	// About is the text it was about when it was written on an earlier release and its line is gone; else empty.
	About string `json:"about"`
	Body  string `json:"body"` // up to 2000 characters
}

// ReviewComment is one that was sent, with what became of it. It stays with the project and is in no published Course.
type ReviewComment struct {
	ID       int64     `json:"id"`
	Revision int32     `json:"revision"` // of the release it is about
	Unit     string    `json:"unit"`
	Title    string    `json:"title"` // the unit's, in that revision
	Path     string    `json:"path"`
	Line     int32     `json:"line"`
	About    string    `json:"about"` // the first 500 bytes of that line
	Body     string    `json:"body"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
	Answer   string    `json:"answer"`
	AnswerBy string    `json:"answerBy"`
	DoneBy   string    `json:"doneBy"`  // empty while it is open
	Changes  int32     `json:"changes"` // an answer names it, so that it takes no other's place
}

// CommentAnswer sets the answer to a comment, empty for none, and whether it is done.
type CommentAnswer struct {
	Changes int32  `json:"changes"`
	Answer  string `json:"answer"` // up to 2000 characters
	Done    bool   `json:"done"`
}

// ReleaseApprove approves the release of this Digest. A Range design needs a Rank, and one whose test runs did not
// pass a Reason.
type ReleaseApprove struct {
	Digest string `json:"digest"`
	Rank   string `json:"rank"`
	Reason string `json:"reason"`
	// Public says who may take a Course from now on: everyone who signs in, or only those it is assigned to. Left out, that
	// stays as it is.
	Public *bool `json:"public,omitempty"`
}

// ReadyMade is the content that comes with this version of Guildhall.
type ReadyMade struct {
	Items []ReadyItem `json:"items"`
	// Digest is of what publishing would do now, which the Admin names.
	Digest string `json:"digest"`
	// Code is what that would newly run on the Ludus host, and Replaces what it takes the place of there.
	Code     []string `json:"code"`
	Replaces []string `json:"replaces"`
	// Templates are those that Ludus has not built and a Range design waits for.
	Templates []ReadyTemplate `json:"templates"`
	// Ludus is empty while it answers, none while it is not connected, or down with the Problem.
	Ludus   string `json:"ludus"`
	Problem string `json:"problem"`
}

// ReadyItem is one Course or Range design that comes with Guildhall.
type ReadyItem struct {
	Kind        string `json:"kind"` // course, ctf or design
	Slug        string `json:"slug"`
	Title       string `json:"title"`
	Description string `json:"description"`
	// State is ready, ludus (it waits for Ludus), template (it waits for one to be built), busy (approved, and not live
	// yet), design (a Course whose Range design is busy), published, or other: people have something else under its name.
	State string `json:"state"`
	Why   string `json:"why"`
	// Uses names the Range designs a Course runs on.
	Uses []string `json:"uses"`
	// Code and Replaces include the Range designs this Course needs to publish.
	Code      []string `json:"code,omitempty"`
	Replaces  []string `json:"replaces,omitempty"`
	ProjectID int64    `json:"projectId"` // 0 for none yet
}

// ReadyTemplate is a template of Ludus that is missing there, unbuilt, or building.
type ReadyTemplate struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// ReadyPublish publishes what is ready of the ready-made content, as shown under this Digest.
type ReadyPublish struct {
	Digest string `json:"digest"`
}

// ReadySelection names the Courses to publish with their required Range designs.
type ReadySelection struct {
	Digest  string   `json:"digest"`
	Courses []string `json:"courses"`
}

// Source is a linked Git repository. Its credential is never given.
type Source struct {
	ID            int64  `json:"id"`
	URL           string `json:"url"`
	Ref           string `json:"ref"`
	Private       bool   `json:"private"` // an Admin linked it, so it may be on a private network
	HasCredential bool   `json:"hasCredential"`
	HostKey       string `json:"hostKey"`
	Commit        string `json:"commit"`
	// CommitAuthor and CommitMessage are what the commit says: nobody checked who made it.
	CommitAuthor  string     `json:"commitAuthor"`
	CommitMessage string     `json:"commitMessage"`
	PulledAt      *time.Time `json:"pulledAt"`
	Problem       string     `json:"problem"`
	LinkedBy      string     `json:"linkedBy"`
}

// SourceLink links a repository. Secret is a token for https, or a private key for ssh. An SSH host whose key is not
// confirmed is refused with that key (409, code host_key), to send back as HostKey once it is checked.
type SourceLink struct {
	URL     string `json:"url"`
	Ref     string `json:"ref"`
	User    string `json:"user"`
	Secret  string `json:"secret"`
	HostKey string `json:"hostKey"`
}

// Key is an API key of the person asking. Key itself is given once, when it is made.
type Key struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	// Opens is what it is for: forge, or org to read its person's Organizations, org-edit to change them too, or settings
	// for an Admin's: what Guildhall's settings are, and whether participants are shown who watches.
	Opens     string     `json:"opens"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt time.Time  `json:"expiresAt"`
	UsedAt    *time.Time `json:"usedAt"`
	Key       string     `json:"key,omitempty"`
}

type KeyCreate struct {
	Name string `json:"name"`
	// Opens is forge when left out.
	Opens string `json:"opens,omitempty"`
	Days  int    `json:"days"`
}

// LMS is another cmi5 LMS that may launch Range Units here, and the only addresses a launch from it may name.
type LMS struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	FetchURL string `json:"fetchUrl"`
	// Endpoint is its record store; empty when adding one is the same as FetchURL.
	Endpoint string `json:"endpoint"`
	// Private: it may be on a private network and answer over http.
	Private   bool `json:"private"`
	Enabled   bool `json:"enabled"`
	MaxPeople int  `json:"maxPeople"`
	MaxRanges int  `json:"maxRanges"`
	People    int  `json:"people"`
	Ranges    int  `json:"ranges"`
	// Refusals are the last reasons its launches were refused for, at most three.
	Refusals []LMSRefusal `json:"refusals,omitempty"`
}

// LMSRefusal is why launches of an LMS were refused, and when one last was.
type LMSRefusal struct {
	At     time.Time `json:"at"`
	Reason string    `json:"reason"`
}

// LMSLaunch is one launch by another LMS, for Admins. State is open, sent, waiting, held (the LMS is off) or stopped.
type LMSLaunch struct {
	ID        int64     `json:"id"`
	Actor     string    `json:"actor"`
	Course    string    `json:"course"`
	Version   int       `json:"version"`
	Unit      string    `json:"unit"`
	Mode      string    `json:"mode"`
	StartedAt time.Time `json:"startedAt"`
	State     string    `json:"state"`
	Problem   string    `json:"problem"`
	Graded    bool      `json:"graded"`
	Passed    bool      `json:"passed"`
	Points    int       `json:"points"`
	Total     int       `json:"total"`
}

// LMSLaunchRequest is the launch URL another LMS opened, as its page read it.
type LMSLaunchRequest struct {
	Release      string `json:"release"`
	Unit         string `json:"unit"`
	Endpoint     string `json:"endpoint"`
	Fetch        string `json:"fetch"`
	Actor        string `json:"actor"`
	Registration string `json:"registration"`
	ActivityID   string `json:"activityId"`
	// Replace signs out whoever is signed in to Guildhall in this browser.
	Replace bool `json:"replace"`
}

// LMSLaunchLook is what a launch would open; SignedIn is who is signed in here now.
type LMSLaunchLook struct {
	LMS      string `json:"lms"`
	Course   string `json:"course"`
	Unit     string `json:"unit"`
	SignedIn string `json:"signedIn"`
}

// LMSSession is the launch the login came from. State is open, ending (its last Submit is being graded) or ended.
type LMSSession struct {
	LMS       string `json:"lms"`
	Slug      string `json:"slug"`
	Unit      string `json:"unit"`
	CourseID  int64  `json:"courseId"`
	Mode      string `json:"mode"`
	State     string `json:"state"`
	Waiting   int    `json:"waiting"` // statements not sent yet
	Stopped   bool   `json:"stopped"` // and not sent any more
	ReturnURL string `json:"returnUrl"`
	// ReturnHost is ReturnURL's; ReturnKnown is whether an Admin's entry for the LMS names it.
	ReturnHost  string `json:"returnHost"`
	ReturnKnown bool   `json:"returnKnown"`
}

// LudusSource identifies a registered source. Omit repository URLs, credentials, owners and raw sync errors.
type LudusSource struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Type           string `json:"type"`
	Description    string `json:"description"`
	License        string `json:"license"`
	LastSyncedAt   string `json:"lastSyncedAt"`
	LastSyncStatus string `json:"lastSyncStatus"`
}

// LudusAsset is a catalog entry, never the configuration, installer or repository address.
type LudusAsset struct {
	Galaxy           bool     `json:"galaxy,omitempty"`
	Kind             string   `json:"kind"`
	Name             string   `json:"name"`
	ID               string   `json:"id"`
	Description      string   `json:"description"`
	Version          string   `json:"version"`
	InstalledVersion string   `json:"installedVersion"`
	State            string   `json:"state"`
	Requires         []string `json:"requires"`
}

// LudusSources lists sources or the catalog of the selected source, read on demand.
type LudusSources struct {
	Sources  []LudusSource `json:"sources"`
	SourceID string        `json:"sourceId"`
	Assets   []LudusAsset  `json:"assets"`
}

// CampaignRubric is public to the assigned class. Staff notes and answers never belong here.
// Each section contributes Weight points out of 100. Minimum is a percentage within that section.
type CampaignRubric struct {
	Instructions string          `json:"instructions"`
	PassMark     int             `json:"passMark"`
	Sections     []RubricSection `json:"sections"`
	Gates        []string        `json:"gates"`
}

type RubricSection struct {
	Title    string            `json:"title"`
	Weight   int               `json:"weight"`
	Minimum  int               `json:"minimum"`
	Criteria []RubricCriterion `json:"criteria"`
}

// Source is manual, quiz or range. An automatic criterion uses the best comparable attempt.
type RubricCriterion struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Guide    string `json:"guide"`
	Max      int    `json:"max"`
	Source   string `json:"source"`
	Course   string `json:"course,omitempty"`
	Unit     string `json:"unit,omitempty"`
	Required bool   `json:"required,omitempty"`
}

type PortfolioRequest struct {
	Revision int    `json:"revision"`
	Text     string `json:"text"`
}

type MarkingRequest struct {
	ShareFeedback bool               `json:"shareFeedback,omitempty"`
	Revision      int                `json:"revision"`
	Marks         map[string]float64 `json:"marks"`
	Gates         []bool             `json:"gates"`
	Feedback      string             `json:"feedback"`
	Release       bool               `json:"release"`
}

type CampaignMark struct {
	Marks    map[string]float64 `json:"marks"`
	Gates    []bool             `json:"gates"`
	Feedback string             `json:"feedback"`
	Released bool               `json:"released"`
	Complete bool               `json:"complete"`
	Passed   bool               `json:"passed"`
	Total    float64            `json:"total"`
}

type CampaignPortfolio struct {
	Previous       *CampaignMark   `json:"previous,omitempty"`
	SharedFeedback string          `json:"sharedFeedback,omitempty"`
	Rubric         *CampaignRubric `json:"rubric,omitempty"`
	Revision       int             `json:"revision"`
	Text           string          `json:"text"`
	Mark           *CampaignMark   `json:"mark,omitempty"`
}

// RemovalImpact counts portfolios, including those of former members.
type RemovalImpact struct {
	Rubric      bool   `json:"rubric"`
	Submissions int    `json:"submissions"`
	Feedback    int    `json:"feedback"`
	Grades      int    `json:"grades"`
	Drafts      int    `json:"drafts"`
	Review      string `json:"review"`
}

// RangeLibrary keeps provider observations separate from reviewed versions.
type RangeLibrary struct {
	CheckedAt    time.Time     `json:"checkedAt"`
	Items        []LibraryItem `json:"items"`
	Dependencies []Dependency  `json:"dependencies"`
}

type LibraryItem struct {
	Starter bool   `json:"starter,omitempty"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Scope   string `json:"scope"`
	Version string `json:"version"`
	Build   string `json:"build"`
}

type LibraryOffers struct {
	Offers []LibraryOffer `json:"offers"`
}

type LibraryOffer struct {
	Source  string `json:"source"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// GalaxyRequest takes a registry identifier, never an arbitrary URL or an installer argument.
type GalaxyRequest struct {
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Version  string `json:"version"`
	Approval string `json:"approval"`
}

type GalaxyReview struct {
	Origin       string   `json:"origin"`
	Digest       string   `json:"digest"`
	Dependencies []string `json:"dependencies"`
	Designs      []string `json:"designs"`
	Blocked      string   `json:"blocked"`
	Approval     string   `json:"approval"`
}

// TemplateReview shows the exact files to approve before any host operation.
type TemplateReview struct {
	Name     string        `json:"name"`
	Digest   string        `json:"digest"`
	Files    []ContentFile `json:"files"`
	Approval string        `json:"approval"`
}

// ActiveCourse is one learner on their retained Course release.
type ActiveCourse struct {
	// Tries is how often they pressed Submit in NextUnit, on any version, without passing it.
	Tries         int    `json:"tries,omitempty"`
	NextUnit      string `json:"nextUnit,omitempty"`
	RangeState    string `json:"rangeState,omitempty"`
	CourseTrainee `tstype:",extends"`
	CourseID      int64  `json:"courseId"`
	Slug          string `json:"slug"`
	Title         string `json:"title"`
}

// InstructorGuide is read separately from all learner material.
type InstructorGuide struct {
	Revision int64       `json:"revision"`
	Notes    string      `json:"notes"`
	Items    []GuideItem `json:"items"`
}

type GuideItem struct {
	Unit     string   `json:"unit"`
	Title    string   `json:"title"`
	Key      string   `json:"key"`
	Prompt   string   `json:"prompt"`
	Ask      string   `json:"ask"`
	Hints    []string `json:"hints"`
	Solution string   `json:"solution"`
	Verify   string   `json:"verify"`
}

type StudyPath struct {
	Title   string   `json:"title"`
	Courses []string `json:"courses"`
}

type PathDraft struct {
	ID        int64      `json:"id"`
	Revision  int64      `json:"revision"`
	Draft     StudyPath  `json:"draft"`
	Published *StudyPath `json:"published,omitempty"`
}

// Scenario refers to a single approved design or one graded activity of a specific release.
type Scenario struct {
	Pilot       bool            `json:"pilot,omitempty"`
	Style       string          `json:"style,omitempty"`
	Minutes     int32           `json:"minutes,omitempty"`
	Rules       string          `json:"rules,omitempty"`
	Resources   string          `json:"resources,omitempty"`
	Task        *SimulationTask `json:"task,omitempty"`
	Previous    int64           `json:"previous,omitempty"`
	ID          int64           `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	BlueprintID int64           `json:"blueprintId"`
	CourseID    int64           `json:"courseId,omitempty"`
	Unit        string          `json:"unit,omitempty"`
	Target      string          `json:"target"`
	VMs         int             `json:"vms"`
	RAM         float64         `json:"ram"`
}
type SimulationLimits struct {
	Budget     int32 `json:"budget,omitempty"`
	PerPerson  int32 `json:"perPerson,omitempty"`
	Concurrent int32 `json:"concurrent,omitempty"`
	Hours      int32 `json:"hours,omitempty"`
}
type SimulationTask struct {
	Title    string       `json:"title,omitempty"`
	Text     string       `json:"text,omitempty"`
	PassMark float64      `json:"passMark,omitempty"`
	Checks   []LearnCheck `json:"checks,omitempty"`
}
type Simulation struct {
	Place     int             `json:"place,omitempty"`
	Style     string          `json:"style,omitempty"`
	Minutes   int32           `json:"minutes,omitempty"`
	Rules     string          `json:"rules,omitempty"`
	Resources string          `json:"resources,omitempty"`
	Task      *SimulationTask `json:"task,omitempty"`
	// Banner is the Range design release whose own picture stands for it; 0 for one without a picture.
	Banner int64 `json:"banner,omitempty"`
	// Lead is who leads it now, for those who take part too. Nobody leads it once whoever did may not run it any more.
	Lead *OrgFace `json:"lead,omitempty"`
	// Runners says who may run it, to those who may.
	Runners       *SimulationRunners `json:"runners,omitempty"`
	PreviousStart *time.Time         `json:"previousStart,omitempty"`
	Cancelled     bool               `json:"cancelled,omitempty"`
	Review        string             `json:"review,omitempty"`
	Limits        *SimulationLimits  `json:"limits,omitempty"`
	ID            int64              `json:"id"`
	ScenarioID    int64              `json:"scenarioId"`
	Name          string             `json:"name"`
	Description   string             `json:"description"`
	StartsAt      time.Time          `json:"startsAt"`
	State         string             `json:"state"`
	Slug          string             `json:"slug,omitempty"`
	Unit          string             `json:"unit,omitempty"`
	Seats         []SimulationSeat   `json:"seats"`
	// Watchers is who is at the Workstation of whoever takes part and asks. Who only watches is among them while
	// WatchersShown, which is there for those who take part.
	Watchers      []Watcher `json:"watchers,omitempty"`
	WatchersShown bool      `json:"watchersShown,omitempty"`
}

// Watcher is somebody at a participant's Workstation besides the participant: does is watch, control, or remote for who has
// the Workstation open themselves.
type Watcher struct {
	Name string `json:"name"`
	Does string `json:"does"`
}

// ShareMessage is what a participant's console page is told over GET /api/ranges/{id}/share. It answers next with the
// picture it shows as a binary message, once that changed or at once for whole.
type ShareMessage struct {
	Who   []Watcher    `json:"who,omitzero"`
	Next  bool         `json:"next,omitempty"`
	Whole bool         `json:"whole,omitempty"`
	Input *ScreenInput `json:"input,omitempty"`
	// Release lets go of every key and button: whoever helped is done.
	Release bool `json:"release,omitempty"`
}

// WatchRequest is what whoever watches says over GET /api/teach/simulations/{id}/ranges/{range}/watch: that they take the
// next picture, that they begin or end helping, and while they help a key or the pointer.
type WatchRequest struct {
	Next    bool         `json:"next,omitempty"`
	Control *bool        `json:"control,omitempty"`
	Input   *ScreenInput `json:"input,omitempty"`
}

// WatchMessage is who is at that Workstation. on: the participant has it open, so there are pictures, which come as binary
// messages. mine: whoever is told this is the one who helps. shown: the participant is shown who only watches.
type WatchMessage struct {
	On     bool      `json:"on"`
	Shown  bool      `json:"shown"`
	Mine   bool      `json:"mine,omitempty"`
	Helper string    `json:"helper,omitempty"`
	Others []Watcher `json:"others,omitempty"`
}

// ScreenInput is one thing done with a keyboard or a pointer. X and Y go from 0 to 1 over the screen.
type ScreenInput struct {
	Do     string  `json:"do" tstype:"'move' | 'down' | 'up' | 'wheel' | 'key' | 'keyup'"`
	X      float64 `json:"x,omitempty"`
	Y      float64 `json:"y,omitempty"`
	Button int     `json:"button,omitempty"`
	By     float64 `json:"by,omitempty"`
	Code   string  `json:"code,omitempty"`
	Key    string  `json:"key,omitempty"`
}

type SimulationHelp struct {
	Requested    time.Time  `json:"requested,omitempty"`
	Acknowledged *time.Time `json:"acknowledged,omitempty"`
	Resolved     *time.Time `json:"resolved,omitempty"`
	Task         string     `json:"task,omitempty"`
}
type SimulationAttempt struct {
	ID      int64         `json:"id,omitempty"`
	At      time.Time     `json:"at,omitempty"`
	Outcome string        `json:"outcome,omitempty"`
	Points  int           `json:"points,omitempty"`
	Total   int           `json:"total,omitempty"`
	Passed  bool          `json:"passed,omitempty"`
	Results []CheckResult `json:"results,omitempty"`
}
type SimulationSeat struct {
	Help       *SimulationHelp `json:"help,omitempty"`
	Feedback   string          `json:"feedback,omitempty"`
	ReviewedAt *time.Time      `json:"reviewedAt,omitempty"`
	// ApprovedAt is when whoever runs it approved what they did: it counts for the Work Roles that ask for this Simulation.
	ApprovedAt *time.Time          `json:"approvedAt,omitempty"`
	Attempts   []SimulationAttempt `json:"attempts,omitempty"`
	Counted    int64               `json:"counted,omitempty"`
	Best       int64               `json:"best,omitempty"`
	StateSince *time.Time          `json:"stateSince,omitempty"`
	CleanupID  int64               `json:"cleanupId,omitempty"`
	RetryAt    *time.Time          `json:"retryAt,omitempty"`
	Cleanup    string              `json:"cleanup,omitempty"`
	Readiness  string              `json:"readiness,omitempty"`
	Progress   *Progress           `json:"progress,omitempty"`
	PersonID   int64               `json:"personId,omitempty"`
	Email      string              `json:"email,omitempty"`
	Name       string              `json:"name,omitempty"`
	Avatar     string              `json:"avatar,omitempty"`
	// Access is open, suspended while the person is kept out for now, or removed once they are out of the Simulation.
	Access  string `json:"access"`
	RangeID int64  `json:"rangeId,omitempty"`
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"`
	Points  int32  `json:"points,omitempty"`
	Total   int32  `json:"total,omitempty"`
}

// PickPerson is somebody to choose, in the list every page chooses people from.
type PickPerson struct {
	ID            int64    `json:"id"`
	Email         string   `json:"email"`
	Name          string   `json:"name"`
	Avatar        string   `json:"avatar"`
	Classes       []string `json:"classes"`
	Organizations []string `json:"organizations"`
	// Staff is true for an Admin, Instructor or Author: they are chosen one by one, never with a group.
	Staff bool `json:"staff"`
	// Why says why they can have no seat or role now, and is empty when they can. With Invited it is only that they did not
	// use their invite yet: such a person can be in a Class, or be named an Owner.
	Why     string `json:"why,omitempty"`
	Invited bool   `json:"invited,omitempty"`
}

// SimulationRunner is a person who may run a Simulation, with why: named, class, role or instructors.
type SimulationRunner struct {
	OrgFace `tstype:",extends"`
	How     []string `json:"how"`
}

// SimulationRunners says who may run a Simulation besides Admins, who always may: the people named, and with By class, role
// or instructors also the Instructors of a Class, the trainers of a Work Role or every Instructor, as they are now.
type SimulationRunners struct {
	By           string             `json:"by"`
	ClassID      int64              `json:"classId,omitempty"`
	Class        string             `json:"class,omitempty"`
	RoleID       int64              `json:"roleId,omitempty"`
	Role         string             `json:"role,omitempty"`
	Organization string             `json:"organization,omitempty"`
	People       []SimulationRunner `json:"people"`
	Lead         *OrgFace           `json:"lead,omitempty"`
	// Left led it and may not run it any more.
	Left *OrgFace `json:"left,omitempty"`
	// Review names this answer, and a change names it back.
	Review string `json:"review"`
}

// RunnersRequest chooses who may run a Simulation. People are named besides what By says. Without LeadID, whoever leads goes
// on, or whoever asks does. Leave says that whoever asks means to give up the right.
type RunnersRequest struct {
	By      string  `json:"by"`
	ClassID int64   `json:"classId,omitempty"`
	RoleID  int64   `json:"roleId,omitempty"`
	People  []int64 `json:"people"`
	LeadID  int64   `json:"leadId,omitempty"`
	Review  string  `json:"review,omitempty"`
	Leave   bool    `json:"leave,omitempty"`
}

// RunnerChoices is what whoever asks may choose from. Staff may choose a Class, every Instructor or people alone; a trainer
// has a Work Role of theirs.
type RunnerChoices struct {
	Staff       bool         `json:"staff"`
	Classes     []RoleName   `json:"classes"`
	Roles       []RunnerRole `json:"roles"`
	Instructors []PickPerson `json:"instructors"`
}

// RunnerRole is a Work Role a Simulation can be for, with the people in it: they are who can take part.
type RunnerRole struct {
	ID           int64        `json:"id"`
	Name         string       `json:"name"`
	Organization string       `json:"organization"`
	People       []PickPerson `json:"people"`
}

// RoleRun is a Simulation of a Work Role as its Owners see it: when it is and who may run it, and nothing of who takes part.
type RoleRun struct {
	ID        int64              `json:"id"`
	Name      string             `json:"name"`
	State     string             `json:"state"`
	Cancelled bool               `json:"cancelled,omitempty"`
	StartsAt  time.Time          `json:"startsAt"`
	RoleID    int64              `json:"roleId"`
	Runners   *SimulationRunners `json:"runners"`
	// Runs is true when whoever asks may run it themself.
	Runs bool `json:"runs"`
}

// AddParticipants adds people to a Simulation. Deploy starts a Range for each of them at once.
type AddParticipants struct {
	People []int64 `json:"people"`
	Deploy bool    `json:"deploy"`
	Review string  `json:"review"`
}

// SeatChange opens, suspends or removes the seat of one participant. Destroy also destroys the Range of whoever is removed.
type SeatChange struct {
	PersonID int64  `json:"personId"`
	Access   string `json:"access"`
	Destroy  bool   `json:"destroy,omitempty"`
	Review   string `json:"review"`
}

type SimulationRow struct {
	// Style and Banner choose its picture, as a Simulation's.
	Style  string   `json:"style"`
	Banner int64    `json:"banner,omitempty"`
	Lead   *OrgFace `json:"lead,omitempty"`
	// Nobody is true when only an Admin may run it any more.
	Nobody       bool      `json:"nobody,omitempty"`
	Cancelled    bool      `json:"cancelled,omitempty"`
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	State        string    `json:"state"`
	StartsAt     time.Time `json:"startsAt"`
	Participants int       `json:"participants"`
	Ready        int       `json:"ready"`
	Issues       int       `json:"issues"`
}

// LearningResult is personal evidence, never permission to reopen the activity.
type LearningResult struct {
	Counted  int64    `json:"counted,omitempty"`
	Latest   int64    `json:"latest,omitempty"`
	Feedback string   `json:"feedback,omitempty"`
	Grade    *float64 `json:"grade,omitempty"`

	Key      string    `json:"key"`
	Kind     string    `json:"kind"`
	Title    string    `json:"title"`
	At       time.Time `json:"at"`
	Outcome  string    `json:"outcome"`
	Release  int64     `json:"release,omitempty"`
	Version  int       `json:"version,omitempty"`
	Activity int64     `json:"activity,omitempty"`
	Attempt  int64     `json:"attempt,omitempty"`
	Points   int       `json:"points"`
	Total    int       `json:"total,omitempty"`
	XP       int       `json:"xp,omitempty"`
	Versions []int     `json:"versions,omitempty"`
	// Style and Banner choose the picture of a Simulation, as its own do.
	Style  string `json:"style,omitempty"`
	Banner int64  `json:"banner,omitempty"`
}

type LearningHistory struct {
	Items []LearningResult `json:"items"`
	Total int              `json:"total"`
	Found int              `json:"found"`
}

type LearningSource struct {
	ClassID int64  `json:"classId,omitempty"`
	Name    string `json:"name,omitempty"`
}

// OrgSite is what Org shows of the Organizations and Work Roles whoever asks works with (GET /api/org).
type OrgSite struct {
	Organizations []Organization `json:"organizations"`
	// Waiting are the people who ask for a Work Role and whom this person may answer, the longest wait first.
	Waiting []RoleRequest `json:"waiting"`
}

// OrgChart is what everybody in an Organization sees of it, and an Admin of all (GET /api/org/chart): each team before those
// in it, with who is right there. Requests, trainers, Classes and who is suspended are for those who run it alone.
type OrgChart struct {
	Teams []ChartTeam `json:"teams"`
}

// ChartTeam is an Organization or a team of one, in the chart. Its Owner says whether whoever asks runs it.
type ChartTeam struct {
	Organization `tstype:",extends"`
	// Right are those in it and in no team of it, its Owners first.
	Right []ChartPerson `json:"right"`
}

// ChartPerson is somebody where they are, with the Work Roles they are in, the highest proficiency level first.
type ChartPerson struct {
	OrgFace `tstype:",extends"`
	Owner   bool        `json:"owner"`
	Invited bool        `json:"invited"` // has not used their invite yet, for whoever runs the team
	Roles   []ChartRole `json:"roles"`
}

// ChartRole is a Work Role somebody is in. Rank is how far up its proficiency level is, from 1, and 0 without one.
type ChartRole struct {
	RoleName `tstype:",extends"`
	Kind     string `json:"kind"` // role or certification
	Level    string `json:"level"`
	Rank     int    `json:"rank"`
}

// Holders is a qualification with everybody who has it, at all its levels, as everybody in the Organization may read it.
type Holders struct {
	ID             int64  `json:"id"`
	OrganizationID int64  `json:"organizationId"`
	Organization   string `json:"organization"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Category       string `json:"category"` // what it is listed under, empty for what has it
	Kind           string `json:"kind"`     // role or certification
	Archived       bool   `json:"archived"`
	// Answers is true when whoever asks decides who gets it, and so may open the rest of it.
	Answers bool `json:"answers"`
	// Book is the number of its Skillbook's version in use, 0 without one.
	Book int `json:"book"`
	// Levels are those it has, the lowest first, or one without a name. Steps is how many the Organization has.
	Levels []HolderLevel `json:"levels"`
	Steps  int           `json:"steps"`
	// Teams are those somebody who has it is in, at any level.
	Teams  []HolderTeam `json:"teams"`
	People Page[Holder] `json:"people"`
}

// HolderLevel is one level of a qualification, which has an id of its own, and how many have it.
type HolderLevel struct {
	ID     int64  `json:"id"`
	Name   string `json:"name"`
	Rank   int    `json:"rank"`
	People int    `json:"people"`
}

// HolderTeam is a team to narrow the list to, with how many of the list are in it or in a team of it.
type HolderTeam struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Within []string `json:"within"` // the names of all it is in, the Organization first
	People int      `json:"people"`
	Has    []int64  `json:"-"`
}

// Holder is somebody who has a qualification, at one of its levels, with the teams they are right in and their other
// qualifications. Whoever has it at two levels is there twice.
type Holder struct {
	OrgFace  `tstype:",extends"`
	Role     ChartRole   `json:"role"`
	Teams    []RoleName  `json:"teams"`
	Others   []ChartRole `json:"others"`
	Disabled bool        `json:"disabled"` // cannot sign in; only those who answer for it read of them
}

// OrgProfile is somebody as the others in their Organization see them (GET /api/org/people/{id}/profile): what the chart says of them, in
// one place. How far they are is there for the person and for whoever decides in that qualification.
type OrgProfile struct {
	OrgFace  `tstype:",extends"`
	Disabled bool          `json:"disabled"` // cannot sign in; only those who run it read of them
	Places   []ProfileTeam `json:"places"`
	Roles    []ProfileRole `json:"roles"`
}

// ProfileTeam is an Organization or team somebody is right in.
type ProfileTeam struct {
	RoleName `tstype:",extends"`
	Within   []string `json:"within"`
	Owner    bool     `json:"owner"`
}

// ProfileRole is a qualification somebody has. Opens is true when whoever asks may open their way through it.
type ProfileRole struct {
	ChartRole    `tstype:",extends"`
	Category     string    `json:"category"`
	Organization string    `json:"organization"`
	Steps        int       `json:"steps"` // how many proficiency levels the Organization has
	Standing     *Standing `json:"standing,omitempty"`
	Opens        bool      `json:"opens"`
}

// Organization is a department with its own Owners, people and Work Roles, or a team in one. A list has each before the
// teams in it.
type Organization struct {
	ID int64 `json:"id"`
	// ParentID is what a team is in, 0 for an Organization, and Within the names of all it is in, the Organization first.
	ParentID    int64    `json:"parentId"`
	Within      []string `json:"within"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	// Owner is true when whoever asks may manage it: an Owner of it or of what it is in, and an Admin. A trainer of one of
	// its Work Roles sees that role alone.
	Owner bool `json:"owner"`
	// Edits is true when they may also rename and retire it: whoever runs what it is in, and an Admin.
	Edits   bool `json:"edits"`
	Retired bool `json:"retired"`
	// People is how many belong to it, for its Owners, and Here how many of them are in no team of it.
	People int `json:"people"`
	Here   int `json:"here"`
	// Levels are the proficiency levels, the lowest first: a team has those of its Organization.
	Levels []RoleName  `json:"levels"`
	Roles  []RoleBrief `json:"roles"`
	// Owners are named to its Owners and Admins.
	Owners []OrgFace `json:"owners"`
}

// OrgFace names a person.
type OrgFace struct {
	ID     int64  `json:"id"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	Avatar string `json:"avatar"`
}

// RoleBrief is a Work Role in a list.
type RoleBrief struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Level       string `json:"level"` // its proficiency level, empty for a role without
	Description string `json:"description"`
	Category    string `json:"category"` // what it is listed under, empty for what has it
	Kind        string `json:"kind"`     // role, or certification for a qualification beside a Work Role, which has no levels
	Archived    bool   `json:"archived"`
	People      int    `json:"people"` // who has it
	Asking      int    `json:"asking"`
	Trainers    int    `json:"trainers"`
}

// RoleRequest is a person who asks for a Work Role.
type RoleRequest struct {
	Person         OrgFace   `json:"person"`
	RoleID         int64     `json:"roleId"`
	Role           string    `json:"role"`
	OrganizationID int64     `json:"organizationId"`
	Organization   string    `json:"organization"`
	At             time.Time `json:"at"`
	Reason         string    `json:"reason"`
	Revision       int64     `json:"revision"`
	// Kind is role, skillbook to open it, certify, or version for one of a Skillbook to approve, which Person changed last.
	Kind string `json:"kind"`
}

// OrgPage is what an Owner reads of their Organization besides its people (GET /api/org/{id}).
type OrgPage struct {
	ID      int64      `json:"id"`
	Classes []OrgClass `json:"classes"`
	// Lately are the last decisions about its Work Roles.
	Lately []RoleEvent `json:"lately"`
	// Retired are the teams in it that were retired, to bring back.
	Retired []RetiredTeam `json:"retired"`
}

// OrgExamples are the example teams that come with Guildhall, for an Owner of the whole Organization (GET /api/org/{id}/examples).
// Offered says that it holds nothing but examples, so that those not there yet can be added.
type OrgExamples struct {
	Offered bool         `json:"offered"`
	Items   []OrgExample `json:"items"`
}

// OrgExample is one of them. TeamID is its team once it was added, and Kept why Remove examples leaves that.
type OrgExample struct {
	Key            string   `json:"key"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Qualifications []string `json:"qualifications"`
	// Courses are those of its training by title, and Missing those of them that are not Public here. With one missing, its
	// Work Role has no training until an Owner chooses a Path.
	Courses []string `json:"courses"`
	Missing []string `json:"missing"`
	// Simulation is the Scenario of its training, empty when its Course is missing.
	Simulation string `json:"simulation,omitempty"`
	TeamID     int64  `json:"teamId,omitempty"`
	Kept       string `json:"kept,omitempty"`
}

// ExamplesRequest names example teams to add (POST /api/org/{id}/examples) or to remove (POST /api/org/{id}/examples/remove).
type ExamplesRequest struct {
	Keys []string `json:"keys"`
}

// ExamplesRemoved names the teams that are gone, and those that were kept with the reason.
type ExamplesRemoved struct {
	Removed []string     `json:"removed"`
	Kept    []OrgExample `json:"kept"`
}

// RetiredTeam is a team nobody works in any more. In is what it is in.
type RetiredTeam struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	In          string `json:"in"`
}

// OrgClass is a Class whose learners the Owners of an Organization choose.
type OrgClass struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Learners int    `json:"learners"`
}

// OrgPerson is somebody of an Organization as its Owners see them: nothing of what they do elsewhere.
type OrgPerson struct {
	OrgFace `tstype:",extends"`
	// Member is false for somebody who only learns in one of its Classes.
	Member   bool `json:"member"`
	Owner    bool `json:"owner"`
	Invited  bool `json:"invited"` // has not used their invite yet
	Disabled bool `json:"disabled"`
	Deleting bool `json:"deleting"`
	// Teams are the teams of the Organization they are in, each before those in it.
	Teams []RoleName `json:"teams"`
	// Roles are the Work Roles they have or ask for here, and Trains the ones they are a trainer of.
	Roles   []PersonRole `json:"roles"`
	Trains  []RoleName   `json:"trains"`
	Classes []OrgClass   `json:"classes"`
}

// RoleName names a Work Role with its level, a team or a level.
type RoleName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// PersonRole is a person's place in a Work Role. State is requested, active, declined, withdrawn or ended.
type PersonRole struct {
	RoleName `tstype:",extends"`
	Level    string `json:"level"` // its proficiency level, with which the name ends, empty for a role without
	State    string `json:"state"`
	// From is what the team is in and has this role, which only whoever runs that changes. It is empty for a role from here.
	From string `json:"from"`
	// Revision is what a decision about it names (RoleDecision).
	Revision int64 `json:"revision"`
}

// WorkRole is a job somebody is trained for, in one Organization and at one proficiency level, with its people and trainers.
type WorkRole struct {
	ID             int64  `json:"id"`
	OrganizationID int64  `json:"organizationId"`
	Organization   string `json:"organization"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	Category       string `json:"category"` // what it is listed under, empty for what has it
	Kind           string `json:"kind"`     // role or certification
	// Level is its proficiency level, empty for a role without, and Levels each level of this role that whoever asks may open.
	Level    string     `json:"level"`
	Levels   []RoleName `json:"levels"`
	Archived bool       `json:"archived"`
	Revision int64      `json:"revision"`
	// Owner is true when whoever asks may edit it, assign it and remove a trainer.
	Owner    bool         `json:"owner"`
	People   []RolePerson `json:"people"`
	Trainers []OrgFace    `json:"trainers"`
	Pipeline Pipeline     `json:"pipeline"`
	// BuildsOn is the Work Role a certification usually stands on, at its least level.
	BuildsOn *RoleName `json:"buildsOn,omitempty"`
	// Certifies is true for an Owner of the Organization, and not for an Admin who is none.
	Certifies bool `json:"certifies"`
	// Book is the Skillbook in use, and Preparing the version being prepared.
	Book      *BookBrief `json:"book,omitempty"`
	Preparing *BookBrief `json:"preparing,omitempty"`
}

// BookBrief is one version of a Skillbook without its line items. State is draft, review, published or replaced.
type BookBrief struct {
	ID          int64      `json:"id"`
	Number      int        `json:"number"`
	State       string     `json:"state"`
	Items       int        `json:"items"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
	ByEmail     string     `json:"byEmail,omitempty"`
	ByName      string     `json:"byName,omitempty"`
}

// Standing is where somebody is on the way through a Work Role. Stage is role for one that asks nothing now, training,
// qualified, signing, submitted or certified.
type Standing struct {
	Stage string `json:"stage"`
	// Skillbook is closed, requested, open, submitted or certified.
	Skillbook   string     `json:"skillbook"`
	QualifiedAt *time.Time `json:"qualifiedAt,omitempty"`
	CertifiedAt *time.Time `json:"certifiedAt,omitempty"`
	// Done of Steps of the pipeline, and Signed of Items of their Skillbook at Version: the one they submitted, else the one
	// in use. Version is 0 without a Skillbook.
	Done    int `json:"done"`
	Steps   int `json:"steps"`
	Signed  int `json:"signed"`
	Items   int `json:"items"`
	Version int `json:"version"`
}

// RoleWay is one person's way through a Work Role: for whoever decides in it (GET /api/work-roles/{id}/people/{person}/way)
// and for the person (GET /api/learn/roles/{id}), who reads no more than they do.
type RoleWay struct {
	ID             int64      `json:"id"`
	OrganizationID int64      `json:"organizationId"`
	Organization   string     `json:"organization"`
	Name           string     `json:"name"`
	Level          string     `json:"level"`
	Kind           string     `json:"kind"`
	Description    string     `json:"description"`
	Archived       bool       `json:"archived"`
	Person         OrgFace    `json:"person"`
	State          string     `json:"state"`
	Revision       int64      `json:"revision"`
	Standing       Standing   `json:"standing"`
	Pipeline       Pipeline   `json:"pipeline"`
	BuildsOn       *BuildsOn  `json:"buildsOn,omitempty"`
	VersionID      int64      `json:"versionId"`
	Intro          string     `json:"intro"`
	Items          []BookItem `json:"items"`
	// Trainers sign, and Last is why the Skillbook was sent back, until it is submitted again.
	Trainers []OrgFace   `json:"trainers"`
	Returned *RoleEvent  `json:"returned,omitempty"`
	History  []RoleEvent `json:"history"`
	// What whoever asks may do now: answer requests, sign, certify, and for the person ask for the role or the Skillbook and
	// submit.
	Answers   bool `json:"answers"`
	Signs     bool `json:"signs"`
	Certifies bool `json:"certifies"`
	Open      bool `json:"open"`
	AskBook   bool `json:"askBook"`
	Submit    bool `json:"submit"`
}

// BuildsOn is the Work Role a certification usually stands on. Has is whether the person has it, at that level or above.
type BuildsOn struct {
	RoleName `tstype:",extends"`
	Has      bool `json:"has"`
}

// BookItem is a line item of somebody's Skillbook. Meaning is what a signature is given for. One with a ScenarioID is a
// Simulation, with the Runs of it the person took part in. Before are signatures that count no more.
type BookItem struct {
	ID         int64         `json:"id"`
	Section    string        `json:"section"`
	Text       string        `json:"text"`
	Meaning    int           `json:"meaning"`
	ScenarioID int64         `json:"scenarioId,omitempty"`
	Scenario   string        `json:"scenario,omitempty"`
	Signature  *Signature    `json:"signature,omitempty"`
	Before     []Signature   `json:"before,omitempty"`
	Runs       []PipelineRun `json:"runs,omitempty"`
}

// Signature is who signed a line item, when and why it was withdrawn if it was. ByEmail is empty once whoever signed was
// erased: the signature counts on.
type Signature struct {
	ID             int64      `json:"id"`
	At             time.Time  `json:"at"`
	ByEmail        string     `json:"byEmail"`
	ByName         string     `json:"byName"`
	ByAvatar       string     `json:"byAvatar"`
	Note           string     `json:"note,omitempty"`
	SimulationID   int64      `json:"simulationId,omitempty"`
	Simulation     string     `json:"simulation,omitempty"`
	WithdrawnAt    *time.Time `json:"withdrawnAt,omitempty"`
	WithdrawnEmail string     `json:"withdrawnEmail,omitempty"`
	WithdrawnName  string     `json:"withdrawnName,omitempty"`
	Reason         string     `json:"reason,omitempty"`
}

// SignRequest signs line items of the version the page showed, each for what it asked then. One that is a Simulation is
// signed on the run it rests on.
type SignRequest struct {
	VersionID    int64      `json:"versionId"`
	Items        []SignItem `json:"items"`
	Note         string     `json:"note"`
	SimulationID int64      `json:"simulationId"`
}

// RunItem is a line item that somebody who took part in a Simulation can have signed on it, for a trainer of their Work Role
// (GET /api/org/simulations/{id}/items).
type RunItem struct {
	Person    OrgFace `json:"person"`
	RoleID    int64   `json:"roleId"`
	Role      string  `json:"role"`
	VersionID int64   `json:"versionId"`
	SignItem  `tstype:",extends"`
	Section   string `json:"section"`
	Text      string `json:"text"`
	Signed    bool   `json:"signed"`
}

// SeatApproval approves what a participant did in a Simulation, or takes that back.
type SeatApproval struct {
	PersonID int64 `json:"personId"`
	Approve  bool  `json:"approve"`
}

// SignItem is a line item and its meaning.
type SignItem struct {
	ID      int64 `json:"id"`
	Meaning int   `json:"meaning"`
}

// SignReply says how many were signed now. What somebody else signed first stays theirs.
type SignReply struct {
	Signed int `json:"signed"`
}

// WithdrawRequest takes back a signature, with why.
type WithdrawRequest struct {
	Reason string `json:"reason"`
}

// Skillbook is that of a Work Role (GET /api/work-roles/{id}/skillbook): the version in use and, for whoever decides in the
// role, the one being prepared.
type Skillbook struct {
	ID             int64        `json:"id"`
	OrganizationID int64        `json:"organizationId"`
	Organization   string       `json:"organization"`
	Name           string       `json:"name"`
	Level          string       `json:"level"`
	Kind           string       `json:"kind"`
	Archived       bool         `json:"archived"`
	Answers        bool         `json:"answers"`
	Owner          bool         `json:"owner"`
	Published      *BookVersion `json:"published,omitempty"`
	Preparing      *BookVersion `json:"preparing,omitempty"`
	// Versions are all that were published, the newest first.
	Versions []BookBrief `json:"versions"`
}

// BookVersion is one version with its line items in order. Of one being prepared it says who changed it, why it was sent
// back, what publishing it means, and whether whoever asks may approve it or why not.
type BookVersion struct {
	BookBrief `tstype:",extends"`
	Intro     string      `json:"intro"`
	Revision  int64       `json:"revision"`
	Lines     []BookLine  `json:"lines"`
	Returned  string      `json:"returned,omitempty"`
	Editors   []OrgFace   `json:"editors,omitempty"`
	Changes   int         `json:"changes,omitempty"`
	NewIntro  bool        `json:"newIntro,omitempty"`
	Impact    *BookImpact `json:"impact,omitempty"`
	Approve   bool        `json:"approve,omitempty"`
	Why       string      `json:"why,omitempty"`
}

// BookLine is a line item in one version. Change says what it is beside the version before: new, asks when it asks for
// something else, words, moved or removed, with its Was text, who suggested it and why.
type BookLine struct {
	ID         int64  `json:"id"`
	Section    string `json:"section"`
	Text       string `json:"text"`
	Meaning    int    `json:"meaning"`
	ScenarioID int64  `json:"scenarioId,omitempty"`
	Scenario   string `json:"scenario,omitempty"`
	Revision   int64  `json:"revision"`
	Change     string `json:"change,omitempty"`
	Was        string `json:"was,omitempty"`
	ByEmail    string `json:"byEmail,omitempty"`
	ByName     string `json:"byName,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

// BookImpact is what publishing a version means for people: who is partway, how many signatures of theirs it asks for anew,
// who waits to be certified on the version they submitted, and who is certified and stays so.
type BookImpact struct {
	Partway    int `json:"partway"`
	Signatures int `json:"signatures"`
	Submitted  int `json:"submitted"`
	Certified  int `json:"certified"`
}

// BookChanges suggests changes to a Skillbook, which gather in the version being prepared. VersionID is the version the page
// showed, and 0 when there was none. A new Intro is for its Revision.
type BookChanges struct {
	VersionID int64        `json:"versionId"`
	Revision  int64        `json:"revision"`
	Intro     *string      `json:"intro,omitempty"`
	Changes   []BookChange `json:"changes"`
}

// BookChange changes one line item at the Revision the page showed, or with an ID of 0 adds one at the end of its section.
// Asks is true when it asks for something else, so that a signature for it is needed anew. With Before it goes in front of
// that line item of its section, and with 0 to its end. Undo takes back what the version being prepared changed in it.
type BookChange struct {
	ID         int64  `json:"id"`
	Revision   int64  `json:"revision"`
	Section    string `json:"section"`
	Text       string `json:"text"`
	ScenarioID int64  `json:"scenarioId"`
	Asks       bool   `json:"asks"`
	Removed    bool   `json:"removed"`
	Undo       bool   `json:"undo"`
	Before     *int64 `json:"before,omitempty"`
	Reason     string `json:"reason"`
}

// BookDecision sends the version being prepared to be approved, sends it back, publishes or drops it, at the revision the page
// showed.
type BookDecision struct {
	VersionID int64  `json:"versionId"`
	Revision  int64  `json:"revision"`
	Reason    string `json:"reason"`
}

// Pipeline is what a Work Role asks before Qualified: a Path and any Simulations. It gives no access. Path is the title, and
// empty when whoever reads may not see each of its Courses. Nobody finishes it while the Path is Hidden.
type Pipeline struct {
	PathID int64          `json:"pathId"`
	Path   string         `json:"path"`
	Hidden bool           `json:"hidden"`
	Steps  []PipelineStep `json:"steps"`
}

// PipelineStep is one Course of the Path or one Simulation. A Course without a Title is one whoever reads may not see.
// Blocked says why nobody new can do it now. Status (not_started, in_progress or passed), At and Runs are of one person.
type PipelineStep struct {
	Kind       string        `json:"kind"` // course or simulation
	Slug       string        `json:"slug,omitempty"`
	ScenarioID int64         `json:"scenarioId,omitempty"`
	Title      string        `json:"title"`
	Blocked    string        `json:"blocked,omitempty"`
	Status     string        `json:"status,omitempty"`
	At         *time.Time    `json:"at,omitempty"`
	Runs       []PipelineRun `json:"runs,omitempty"`
	// Has are those in the Work Role who have done it, for whoever decides in it.
	Has []int64 `json:"has,omitempty"`
}

// PipelineRun is a Simulation somebody takes or took part in. Took is true once they had a Range in it.
type PipelineRun struct {
	ID         int64      `json:"id"`
	ScenarioID int64      `json:"scenarioId"`
	Name       string     `json:"name"`
	State      string     `json:"state"`
	StartsAt   time.Time  `json:"startsAt"`
	Took       bool       `json:"took"`
	ApprovedAt *time.Time `json:"approvedAt,omitempty"`
}

// PipelineRequest sets the pipeline of a Work Role, with 0 for no Path. BuildsOn is the Work Role, at its least level, that a
// certification usually stands on: a hint to whoever certifies.
type PipelineRequest struct {
	PathID      int64   `json:"pathId"`
	ScenarioIDs []int64 `json:"scenarioIds"`
	BuildsOn    int64   `json:"buildsOn"`
	Revision    int64   `json:"revision"`
}

// PipelineChoices are the Paths and Scenarios an Owner can choose for a pipeline.
type PipelineChoices struct {
	Paths     []PathChoice `json:"paths"`
	Scenarios []RoleName   `json:"scenarios"`
}

// PathChoice is a published Path with the titles of its Courses.
type PathChoice struct {
	ID      int64    `json:"id"`
	Title   string   `json:"title"`
	Courses []string `json:"courses"`
}

// RolePerson is a person who has, had or asks for a Work Role, with the last decision about them.
type RolePerson struct {
	OrgFace  `tstype:",extends"`
	State    string    `json:"state"`
	Revision int64     `json:"revision"`
	Trainer  bool      `json:"trainer"`
	Last     RoleEvent `json:"last"`
	Standing Standing  `json:"standing"`
}

// RoleEvent is one decision about a person in a Work Role: who, when and why. Kind is requested, withdrawn, approved,
// declined, assigned or ended, qualified, book_requested, book_withdrawn, book_opened or book_declined for the Skillbook, and
// submitted, returned or certified. ByEmail is empty once whoever decided was erased, and for who is Qualified by what they did.
type RoleEvent struct {
	Kind    string    `json:"kind"`
	At      time.Time `json:"at"`
	Reason  string    `json:"reason"`
	ByEmail string    `json:"byEmail"`
	ByName  string    `json:"byName"`
	// Person and Role are named in a list of several.
	Person *OrgFace  `json:"person,omitempty"`
	Role   *RoleName `json:"role,omitempty"`
}

// Readiness is how many people an Organization or team has and needs in its Work Roles (GET /api/org/{id}/readiness), in sums
// and without a name: for everybody in the Organization.
type Readiness struct {
	ID    int64       `json:"id"`
	Name  string      `json:"name"`
	Roles []ReadyRole `json:"roles"`
	// Teams are the Organization or team itself and then those in it, each before what is in it.
	Teams []ReadyTeam `json:"teams"`
}

// ReadyRole is a Work Role at one level, or a certification. Rank is its level from 1.
type ReadyRole struct {
	RoleName `tstype:",extends"`
	Level    string `json:"level"`
	Rank     int    `json:"rank"`
	Kind     string `json:"kind"`
}

// ReadyTeam is one team with what it has and needs. Owner is true when whoever asks sets its targets.
type ReadyTeam struct {
	RoleName `tstype:",extends"`
	ParentID int64       `json:"parentId"`
	Within   []string    `json:"within"`
	People   int         `json:"people"`
	Owner    bool        `json:"owner"`
	Counts   []ReadyLine `json:"counts"`
}

// ReadyLine is a Work Role in one team with the teams in it: how many there are at each Stage, and how many it needs. Own is
// what the team needs besides the teams in it. Ready are those certified and, while the role has no Skillbook in use, those
// with nothing more to do in it: they fill the places needed, and Missing is how many stay open. Coming is how many of those
// have somebody of the same team on the way, so that for the rest there is nobody yet.
type ReadyLine struct {
	RoleID    int64 `json:"roleId"`
	Role      int   `json:"role"`
	Training  int   `json:"training"`
	Qualified int   `json:"qualified"`
	Signing   int   `json:"signing"`
	Submitted int   `json:"submitted"`
	Certified int   `json:"certified"`
	Ready     int   `json:"ready"`
	Own       int   `json:"own"`
	Needs     int   `json:"needs"`
	Missing   int   `json:"missing"`
	Coming    int   `json:"coming"`
}

// TargetRequest sets how many people a team needs in a Work Role besides the teams in it. 0 asks for none. Was is what the
// page showed.
type TargetRequest struct {
	RoleID int64 `json:"roleId"`
	Needs  int   `json:"needs"`
	Was    int   `json:"was"`
}

// PersonStanding is how far one person is in one Work Role, for an Owner (GET /api/org/{id}/standings/page). Since is the last thing decided or done.
type PersonStanding struct {
	OrgFace  `tstype:",extends"`
	Role     ReadyRole  `json:"role"`
	Teams    []RoleName `json:"teams"`
	Standing Standing   `json:"standing"`
	Since    time.Time  `json:"since"`
}

// LevelsRequest sets the proficiency levels of an Organization, the lowest first. One with an ID keeps its Work Roles under
// a new name or place, one with 0 is new, and one left out goes, unless a Work Role has it.
type LevelsRequest struct {
	Levels []RoleName `json:"levels"`
}

// WorkRoleRequest makes or edits a Work Role. Revision is the one the page showed. A new one is made at each of the levels,
// or without one.
type WorkRoleRequest struct {
	LevelIDs    []int64 `json:"levelIds"`
	Name        string  `json:"name"`
	Description string  `json:"description"`
	// Category is what it is listed under, any words; empty for the name of the Organization or team that has it. Without it
	// a change keeps the category.
	Category *string `json:"category,omitempty"`
	// Kind is role, which it is when left out, or certification. It is chosen when the qualification is made, and stays.
	Kind     string `json:"kind,omitempty"`
	Archived bool   `json:"archived"`
	Revision int64  `json:"revision"`
}

// TrainerRequest ticks or unticks a person as a trainer of a Work Role.
type TrainerRequest struct {
	PersonID int64 `json:"personId"`
	Trains   bool  `json:"trains"`
}

// RoleDecision is a decision about a person in a Work Role, made on the revision the page showed.
type RoleDecision struct {
	Reason   string `json:"reason"`
	Revision int64  `json:"revision"`
	// VersionID is the version of the Skillbook the page showed, to submit it.
	VersionID int64 `json:"versionId,omitempty"`
}

// LearnRoles are the Work Roles of a person, and those they can ask for (GET /api/learn/roles).
type LearnRoles struct {
	// Organizations are the ones they belong to: they can ask for the Work Roles of these.
	Organizations []string    `json:"organizations"`
	Roles         []LearnRole `json:"roles"`
}

// LearnRole is a Work Role as a learner sees it. State is empty when they never had to do with it.
type LearnRole struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Level        string     `json:"level"`
	Kind         string     `json:"kind"` // role or certification
	Description  string     `json:"description"`
	Category     string     `json:"category"`
	Organization string     `json:"organization"`
	Archived     bool       `json:"archived"`
	State        string     `json:"state"`
	Revision     int64      `json:"revision"`
	Last         *RoleEvent `json:"last,omitempty"`
	// Team is the team or Organization it is of, and Yours that they are in that team.
	Team  string `json:"team"`
	Yours bool   `json:"yours"`
	// Open is true when they can ask for it now. Then Steps is how much its training asks, and Book that it has a Skillbook.
	Open  bool `json:"open"`
	Steps int  `json:"steps,omitempty"`
	Book  bool `json:"book,omitempty"`
	// Standing is theirs, once they are in it. AskBook and Submit say what they can do next, and Returned that it was sent back.
	Standing *Standing `json:"standing,omitempty"`
	AskBook  bool      `json:"askBook"`
	Submit   bool      `json:"submit"`
	Returned bool      `json:"returned"`
}

// OrganizationRequest makes or changes an Organization, by an Admin, or a team, by whoever runs what it is in.
type OrganizationRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Retired     bool   `json:"retired"`
}

// OwnerRequest names a person an Owner of an Organization, or takes that away.
type OwnerRequest struct {
	PersonID int64 `json:"personId"`
	Owner    bool  `json:"owner"`
}
