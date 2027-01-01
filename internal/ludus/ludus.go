// Package ludus is Guildhall's hand-written client for the Ludus REST API, with
// only the calls Guildhall uses. Reference: the Ludus OpenAPI spec at tag 2.3.11
// (docs/static/api/ludus.openapi.yaml in gitlab.com/badsectorlabs/ludus).
package ludus

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// MinVersion is the oldest Ludus release Guildhall supports: setup refuses an older one, and one that turned older gets a
// warning.
const MinVersion = "2.3.11"

// StatusError is a Ludus reply other than 2xx, or a 2xx reply saying the action failed: the server was reached but refused.
type StatusError struct {
	Status  int
	Message string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("Ludus answered %d: %s", e.Status, e.Message)
}

// Version returns the Ludus server version, such as 2.3.11+0eae8f02.
func (c *Client) Version(ctx context.Context) (string, error) {
	var out struct {
		Version string `json:"version"`
	}
	err := c.get(ctx, "/", &out)
	return out.Version, err
}

type User struct {
	UserID  string `json:"userID"`
	Name    string `json:"name"`
	IsAdmin bool   `json:"isAdmin"`
}

// Self returns the Ludus user the admin key belongs to.
func (c *Client) Self(ctx context.Context) (User, error) {
	var out []User
	if err := c.get(ctx, "/user", &out); err != nil {
		return User{}, err
	}
	if len(out) != 1 {
		return User{}, fmt.Errorf("Ludus returned %d users for the key's own user", len(out))
	}
	return out[0], nil
}

// Tier returns Community, Pro, or Enterprise from the license entitlements.
// Source: GET /license (ludus-api/api_license.go at tag 2.3.11) and an
// Enterprise server of that version. Pro is assumed from WEB_UI or PRO_ROLES.
func (c *Client) Tier(ctx context.Context) (string, error) {
	var out struct {
		Entitlements []string `json:"entitlements"`
	}
	if err := c.get(ctx, "/license", &out); err != nil {
		return "", err
	}
	switch {
	case slices.Contains(out.Entitlements, "ENTERPRISE_PLUGIN"):
		return "Enterprise", nil
	case slices.Contains(out.Entitlements, "WEB_UI"), slices.Contains(out.Entitlements, "PRO_ROLES"):
		return "Pro", nil
	}
	return "Community", nil
}

// Users lists every Ludus user (admin only).
func (c *Client) Users(ctx context.Context) ([]User, error) {
	var out []User
	err := c.get(ctx, "/user/all", &out)
	return out, err
}

// User finds one Ludus user by ID (admin only).
func (c *Client) User(ctx context.Context, userID string) (u User, found bool, err error) {
	users, err := c.Users(ctx)
	for _, u := range users {
		if u.UserID == userID {
			return u, true, nil
		}
	}
	return User{}, false, err
}

// AddUser creates a non-admin Ludus user. Ludus answers with the new user's API
// key; it is discarded unread.
func (c *Client) AddUser(ctx context.Context, userID, name, email string) error {
	body, _ := json.Marshal(map[string]any{"userID": userID, "name": name, "email": email, "isAdmin": false})
	return c.Do(ctx, http.MethodPost, "/user", "application/json", bytes.NewReader(body), nil)
}

// ResetKey makes a new API key for the Ludus user and returns it; the old key stops
// working at once (GET /user/apikey). The key is never stored or logged.
func (c *Client) ResetKey(ctx context.Context, userID string) (string, error) {
	var out struct {
		Result struct {
			APIKey string `json:"apiKey"`
		} `json:"result"`
	}
	err := c.get(ctx, "/user/apikey?userID="+url.QueryEscape(userID), &out)
	if err == nil && out.Result.APIKey == "" {
		err = errors.New("Ludus returned no API key")
	}
	return out.Result.APIKey, err
}

// DeleteUser removes a Ludus user and leaves every Range it holds. deleteDefaultRange is never sent: it force-deletes
// whichever Range the user made their default, which may be their own work (DeleteUser in api_user_management.go at 2.3.11).
func (c *Client) DeleteUser(ctx context.Context, userID string) error {
	return c.Do(ctx, http.MethodDelete, "/user/"+url.PathEscape(userID), "", nil, nil)
}

// WireGuard returns the user's WireGuard client config, built by Ludus when called.
func (c *Client) WireGuard(ctx context.Context, userID string) (string, error) {
	var out struct {
		Result struct {
			WireGuardConfig string `json:"wireGuardConfig"`
		} `json:"result"`
	}
	err := c.get(ctx, "/user/wireguard?userID="+url.QueryEscape(userID), &out)
	return out.Result.WireGuardConfig, err
}

// An Admin's install of an approved Dependency puts roles and collections globally through the admin key, so every
// person's Range can use them, and force replaces an older copy of the same name (Approval itself installs nothing).
// Ludus installs synchronously. Sources: api_ansible.go and api_template_management.go at 2.3.11.

// UploadRole installs a role from tarball, a tar holding the role under name/
// as the ludus CLI packs one. Ludus names the role after the uploaded file, minus
// its archive suffix (InstallRoleFromTar, api_ansible.go at 2.3.11).
func (c *Client) UploadRole(ctx context.Context, name string, tarball []byte) error {
	return c.uploadRole(ctx, name, tarball, true)
}

// AddGalaxy never forces a replacement over a shared copy that arrived after review.
func (c *Client) AddGalaxy(ctx context.Context, kind, name, version string, role []byte) error {
	if kind == "role" {
		return c.uploadRole(ctx, name, role, false)
	}
	return c.installCollection(ctx, name, version, false)
}

func (c *Client) uploadRole(ctx context.Context, name string, tarball []byte, force bool) error {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	mw.WriteField("global", "true")
	mw.WriteField("force", strconv.FormatBool(force)) // without it Ludus answers success and keeps the old content
	fw, _ := mw.CreateFormFile("file", name+".tar")
	fw.Write(tarball)
	mw.Close()
	return c.Do(ctx, http.MethodPut, "/ansible/role/fromtar", mw.FormDataContentType(), &b, nil)
}

// InstallRole installs a galaxy role at version.
func (c *Client) InstallRole(ctx context.Context, name, version string) error {
	body, _ := json.Marshal(map[string]any{"role": name, "version": version, "action": "install", "global": true, "force": true})
	return c.Do(ctx, http.MethodPost, "/ansible/role", "application/json", bytes.NewReader(body), nil)
}

// InstallCollection installs a galaxy collection at version.
func (c *Client) InstallCollection(ctx context.Context, name, version string) error {
	return c.installCollection(ctx, name, version, true)
}

func (c *Client) installCollection(ctx context.Context, name, version string, force bool) error {
	body, _ := json.Marshal(map[string]any{"collection": name, "version": version, "action": "install", "global": true, "force": force})
	return c.Do(ctx, http.MethodPost, "/ansible/collection", "application/json", bytes.NewReader(body), nil)
}

// BuildTemplate starts building a template in the background. Ludus skips a
// template that is built or already building, and answers 404 for one it does not have.
func (c *Client) BuildTemplate(ctx context.Context, name string) error {
	body, _ := json.Marshal(map[string]any{"templates": []string{name}})
	return c.Do(ctx, http.MethodPost, "/templates", "application/json", bytes.NewReader(body), nil)
}

// InstallTemplate installs the one template in source, a gzipped Ludus source holding it under templates/<name>/,
// into the admin key's own templates, where Ludus holds none of that name: it repacks the template as a tar under a
// fresh top folder and uploads it without force (PutTemplateTar in api_template_management.go at 2.3.11). Ludus
// answers success only once it added the template, and refuses a template name it already has, which comes back as
// a *TemplateExistsError with nothing changed. A source install answers success for a name it already has and keeps that copy. The top
// folder is fresh for each upload because deleting a template removes only its packer file's folder, so a packer file in a subfolder
// leaves the top folder behind, which would refuse the next upload of that folder (seen live). Once added,
// Ludus must list the template under name: it reads the name from the packer file itself.
func (c *Client) InstallTemplate(ctx context.Context, name string, source []byte) error {
	plain, err := templateTar(name, name+"-"+strconv.FormatInt(time.Now().UnixNano(), 36), source)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	mw.WriteField("force", "false")
	fw, _ := mw.CreateFormFile("file", name+".tar")
	fw.Write(plain)
	mw.Close()
	err = c.once(ctx, http.MethodPut, "/templates", mw.FormDataContentType(), &b)
	var refused *StatusError
	if errors.As(err, &refused) && (strings.Contains(refused.Message, "already present on the server") || strings.Contains(refused.Message, "does not belong to you")) {
		return &TemplateExistsError{Name: name, Message: refused.Message}
	} else if err != nil {
		return err
	}
	ts, err := c.Templates(ctx)
	if err != nil { // uncertain, whatever this second call answered: Ludus did take the upload
		return fmt.Errorf("Ludus took the template %s, but did not list it: %v", name, err)
	}
	if !slices.ContainsFunc(ts, func(t Template) bool { return t.Name == name }) {
		return &StatusError{Status: http.StatusOK, Message: "Ludus added the upload under another template name than " + name}
	}
	return nil
}

// TemplateExistsError is Ludus refusing a template upload because it already holds a template or folder of the name.
type TemplateExistsError struct{ Name, Message string }

func (e *TemplateExistsError) Error() string {
	return fmt.Sprintf("Ludus already holds a template named %s: %s", e.Name, e.Message)
}

// templateTar repacks the template under templates/<name>/ in a gzipped source as a plain tar whose one root folder
// is root/, the form PutTemplateTar takes.
func templateTar(name, root string, source []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(source))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	var out bytes.Buffer
	tw := tar.NewWriter(&out)
	if err := tw.WriteHeader(&tar.Header{Name: root + "/", Mode: 0o755, Typeflag: tar.TypeDir}); err != nil {
		return nil, err
	}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		rel, ok := strings.CutPrefix(hdr.Name, "templates/"+name+"/")
		if !ok || hdr.Typeflag != tar.TypeReg {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: root + "/" + rel, Mode: 0o644, Size: hdr.Size, Typeflag: tar.TypeReg}); err != nil {
			return nil, err
		}
		if _, err := io.Copy(tw, tr); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil { // writes the last file's padding and the two end blocks
		return nil, err
	}
	return out.Bytes(), nil
}

// DeleteTemplate removes a template and its built VM (DeleteTemplate in api_template_management.go at 2.3.11).
func (c *Client) DeleteTemplate(ctx context.Context, name string) error {
	return c.Do(ctx, http.MethodDelete, "/template/"+url.PathEscape(name), "", nil, nil)
}

// Template is one template Ludus has.
type Template struct {
	Name  string `json:"name"`
	Built bool   `json:"built"`
	OS    string `json:"os"` // linux, windows, or what else the template says
}

// Templates lists every template Ludus has.
func (c *Client) Templates(ctx context.Context) ([]Template, error) {
	var out []Template
	err := c.get(ctx, "/templates", &out)
	return out, err
}

// ConfigSchema is the JSON Schema the server gives editors for a range config. Guildhall ships no copy: it is Ludus's, and
// another version's says something else.
func (c *Client) ConfigSchema(ctx context.Context) (out json.RawMessage, err error) {
	err = c.do(ctx, http.MethodGet, "/ludus/schemas/range-config.json", "", nil, &out)
	return out, err
}

// BuildingTemplates names the templates being built now, by anyone.
func (c *Client) BuildingTemplates(ctx context.Context) ([]string, error) {
	var out []struct {
		Template string `json:"template"`
	}
	err := c.get(ctx, "/templates/status", &out)
	names := make([]string, 0, len(out))
	for _, t := range out {
		names = append(names, t.Template)
	}
	return names, err
}

// Range calls act as one Ludus user through the admin key plus ?userID=, so
// Ludus itself refuses a Range that user has no access to (middleware.go at 2.3.11).

// Range is what Guildhall reads of a Ludus Range.
type Range struct {
	RangeID     string `json:"rangeID"`
	Name        string `json:"name"` // as given at create
	RangeNumber int    `json:"rangeNumber"`
	// RangeState is NEVER DEPLOYED, DEPLOYING, SUCCESS, ERROR, ABORTED, DESTROYING, or DESTROYED.
	RangeState string `json:"rangeState"`
	VMs        []VM   `json:"VMs"`
}

// VM is one VM of a Range, as GET /range lists it.
type VM struct {
	ProxmoxID int    `json:"proxmoxID"`
	Name      string `json:"name"`
	PoweredOn bool   `json:"poweredOn"`
	IP        string `json:"ip"` // empty until the guest reports one
	IsRouter  bool   `json:"isRouter"`
	// RAM is the VM's memory in whole GB, rounded down from Proxmox's maxmem (utils.go at 2.3.11).
	RAM int `json:"ram"`
}

// RangeUser is one user with access to a Range; AccessType is Direct, Group Member, or Group Manager.
type RangeUser struct {
	UserID     string `json:"userID"`
	AccessType string `json:"accessType"`
}

// RangeUsers lists every user with access to the Range (admin only; ListRangeUsers in api_range_management.go at 2.3.11).
func (c *Client) RangeUsers(ctx context.Context, rangeID string) ([]RangeUser, error) {
	var out []RangeUser
	err := c.get(ctx, "/ranges/"+url.PathEscape(rangeID)+"/users", &out)
	return out, err
}

// Config returns the Range's range-config.yml.
func (c *Client) Config(ctx context.Context, userID, rangeID string) (string, error) {
	var out struct {
		Result string `json:"result"`
	}
	err := c.get(ctx, "/range/config"+rangeQuery(userID, rangeID), &out)
	return out.Result, err
}

// OwnContent names the roles and the collections the Ludus user installed for itself, not the global ones
// (GetRolesAndCollections in api_ansible.go at 2.3.11, which omits global when false).
func (c *Client) OwnContent(ctx context.Context, userID string) (roles, collections []string, err error) {
	var out []struct {
		Name, Type string
		Global     bool
	}
	err = c.get(ctx, "/ansible?userID="+url.QueryEscape(userID), &out)
	for _, x := range out {
		switch {
		case x.Global:
		case x.Type == "role":
			roles = append(roles, x.Name)
		case x.Type == "collection":
			collections = append(collections, x.Name)
		}
	}
	return roles, collections, err
}

// OwnCollection reports the user's own copy of the collection name as Ludus lists it: listed false when it lists
// none, version "" when it lists one without a version. Ludus 2.3.11 reads the version from the copy's MANIFEST.json
// or galaxy.yml and leaves out a copy with neither (scanCollectionBase and readInstalledCollectionVersion at 2.3.11),
// so the answer names a version, never the files.
func (c *Client) OwnCollection(ctx context.Context, userID, name string) (version string, listed bool, err error) {
	var out []struct {
		Name, Type string
		Version    *string
		Global     bool
	}
	if err := c.get(ctx, "/ansible?userID="+url.QueryEscape(userID), &out); err != nil {
		return "", false, err
	}
	for _, x := range out {
		if !x.Global && x.Type == "collection" && x.Name == name {
			if x.Version != nil && *x.Version != "null" {
				version = *x.Version
			}
			return version, true, nil
		}
	}
	return "", false, nil
}

// GlobalRoles names the roles installed for every user, by anyone.
func (c *Client) GlobalRoles(ctx context.Context) ([]string, error) {
	return c.roles(ctx, "", true)
}

// Installed is one global role or collection on the Ludus server, with the version Ludus reports: empty when it
// reports none. Ludus 2.3.11 reports "(unknown version)" for a role with an empty receipt (GetRolesAndCollections in
// api_ansible.go at 2.3.11), reads the receipt as text, so a role uploaded from a tar showed the string "null" on the
// live server, and its API documents the version as nullable.
type Installed struct {
	Kind, Name, Version string
}

// Global lists the roles and collections installed for every user, with their versions.
func (c *Client) Global(ctx context.Context) ([]Installed, error) {
	global, _, err := c.Ansible(ctx)
	return global, err
}

// Ansible reads both scopes with the service identity. Only the global copy is shared by Ranges.
func (c *Client) Ansible(ctx context.Context) (global, personal []Installed, err error) {
	var out []struct {
		Name, Type string
		Version    *string
		Global     bool
	}
	if err := c.get(ctx, "/ansible", &out); err != nil {
		return nil, nil, err // never a partial list: a missing item must mean Ludus does not hold it
	}
	global = []Installed{} // a successful answer with nothing global is an empty inventory, not no answer
	for _, x := range out {
		if x.Type != "role" && x.Type != "collection" {
			continue
		}
		v := ""
		// The live 2.3.11 server answered the string "null" for an uploaded role; JSON null and the
		// "(unknown version)" placeholder mean the same.
		if x.Version != nil && *x.Version != "(unknown version)" && *x.Version != "null" {
			v = *x.Version
		}
		item := Installed{Kind: x.Type, Name: x.Name, Version: v}
		if x.Global {
			global = append(global, item)
		} else {
			personal = append(personal, item)
		}
	}
	return global, personal, nil
}

// roles names the roles GET /ansible lists for query, the global ones or the user's own.
func (c *Client) roles(ctx context.Context, query string, global bool) ([]string, error) {
	var out []struct {
		Name, Type string
		Global     bool
	}
	err := c.get(ctx, "/ansible"+query, &out)
	var names []string
	for _, x := range out {
		if x.Type == "role" && x.Global == global {
			names = append(names, x.Name)
		}
	}
	return names, err
}

// AllRanges lists every Range on the server (admin key).
func (c *Client) AllRanges(ctx context.Context) ([]Range, error) {
	var out []Range
	err := c.get(ctx, "/range/all", &out)
	return out, err
}

// CreateRange creates an empty Range numbered number for userID. Ludus 2.3.11
// takes the owner only from the body (CreateRange ignores ?userID=); it is sent
// in both so the call reads the same as every other Range call.
func (c *Client) CreateRange(ctx context.Context, userID, rangeID, name string, number int) error {
	body, _ := json.Marshal(map[string]any{"rangeID": rangeID, "name": name, "rangeNumber": number, "userID": []string{userID}})
	return c.alone(ctx, 0, func(ctx context.Context) error {
		return c.once(ctx, http.MethodPost, "/ranges/create"+rangeQuery(userID, ""), "application/json", bytes.NewReader(body))
	}, userID)
}

// GetRange returns one Range as userID sees it.
func (c *Client) GetRange(ctx context.Context, userID, rangeID string) (Range, error) {
	var out Range
	defer c.turn(ctx, rangeID)()
	err := c.get(ctx, "/range"+rangeQuery(userID, rangeID), &out)
	return out, err
}

// turnWait is how long a read of a Range waits for the one before it: several usual ones, and no longer, as a Ludus that
// hangs would make each wait for all before it.
const turnWait = 5 * time.Second

// turn waits until nobody reads the Range, and returns what lets the next one. Ludus renews its record of the VMs while it
// answers, and a second read at that moment finds VMs powered off that are on (seen at 2.3.11).
func (c *Client) turn(ctx context.Context, rangeID string) (done func()) {
	v, _ := c.reading.LoadOrStore(rangeID, make(chan struct{}, 1))
	one := v.(chan struct{})
	wait := time.NewTimer(turnWait)
	defer wait.Stop()
	select {
	case one <- struct{}{}:
		return func() { <-one }
	case <-ctx.Done():
	case <-wait.C:
	}
	return func() {}
}

// PutConfig replaces the Range's range-config.yml.
func (c *Client) PutConfig(ctx context.Context, userID, rangeID, config string) error {
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	fw, _ := mw.CreateFormFile("file", "range-config.yml")
	fw.Write([]byte(config))
	mw.Close()
	return c.Do(ctx, http.MethodPut, "/range/config"+rangeQuery(userID, rangeID), mw.FormDataContentType(), &b, nil)
}

// Deploy starts a full deploy; Ludus runs it in the background.
func (c *Client) Deploy(ctx context.Context, userID, rangeID string) error {
	return c.Do(ctx, http.MethodPost, "/range/deploy"+rangeQuery(userID, rangeID), "application/json", strings.NewReader("{}"), nil)
}

// ErrNoDeploy is Ludus answering that no deploy of the Range runs.
var ErrNoDeploy = errors.New("Ludus runs no deploy of this Range")

// AbortDeploy stops the deploy of the Range. Ludus answers once its processes have ended, which it gives 15 seconds, and
// leaves the VMs made so far. With no process it answers 500 (AbortAnsible in api_range_management.go at 2.3.11).
func (c *Client) AbortDeploy(ctx context.Context, userID, rangeID string) error {
	err := c.Do(ctx, http.MethodPost, "/range/abort"+rangeQuery(userID, rangeID), "", nil, nil)
	var se *StatusError
	if errors.As(err, &se) && se.Status == http.StatusInternalServerError && strings.Contains(se.Error(), "no ansible process found") {
		return ErrNoDeploy
	}
	return err
}

// Power powers every VM of the Range on or off; Ludus carries on in the background.
func (c *Client) Power(ctx context.Context, userID, rangeID string, on bool) error {
	path := "/range/poweroff"
	if on {
		path = "/range/poweron"
	}
	return c.Do(ctx, http.MethodPut, path+rangeQuery(userID, rangeID), "application/json", strings.NewReader(`{"machines":["all"]}`), nil)
}

// Snapshot takes a snapshot called name of every VM of the Range, without RAM. Ludus answers
// once Proxmox is done, with 200 and a list of the VMs that failed (CreateSnapshot in
// api_snapshot_management.go at 2.3.11). A VM that already has the snapshot, from an earlier try, counts as done.
func (c *Client) Snapshot(ctx context.Context, userID, rangeID, name string) error {
	return c.snapshots(ctx, "create", userID, rangeID, name)
}

// Rollback rolls every VM of the Range back to the snapshot called name. A snapshot without RAM
// leaves each VM stopped while Ludus still reports it powered on (docs/dev/ludus.md).
func (c *Client) Rollback(ctx context.Context, userID, rangeID, name string) error {
	return c.snapshots(ctx, "rollback", userID, rangeID, name)
}

func (c *Client) snapshots(ctx context.Context, op, userID, rangeID, name string) error {
	body, _ := json.Marshal(map[string]any{"name": name})
	var out struct {
		Errors []struct{ Vmname, Error string }
	}
	if err := c.Do(ctx, http.MethodPost, "/snapshots/"+op+rangeQuery(userID, rangeID), "application/json", bytes.NewReader(body), &out); err != nil {
		return err
	}
	var errs []error
	for _, e := range out.Errors {
		if op == "create" && strings.Contains(e.Error, "already used") { // Proxmox: "snapshot name '...' already used"
			continue
		}
		errs = append(errs, fmt.Errorf("snapshot %s of %s: %s", op, e.Vmname, e.Error))
	}
	if len(errs) > 0 {
		return fmt.Errorf("%w: %w", ErrSnapshot, errors.Join(errs...))
	}
	return nil
}

// ErrSnapshot is Ludus answering that a snapshot or rollback failed on some VM: Proxmox has already given its answer.
var ErrSnapshot = errors.New("Ludus could not snapshot or roll back every VM")

// ConsoleTicket asks for a one-time VNC ticket and password for the VM with Proxmox ID vmid.
// Ludus asks Proxmox as userID, so it refuses a VM that user cannot reach (api_console.go at 2.3.11).
func (c *Client) ConsoleTicket(ctx context.Context, userID string, vmid int) (ticket, password string, err error) {
	var out struct{ Ticket, Password string }
	err = c.get(ctx, "/vm/console/ticket?"+url.Values{"VMID": {strconv.Itoa(vmid)}, "userID": {userID}}.Encode(), &out)
	return out.Ticket, out.Password, err
}

// ConsoleView proxies the browser's VNC WebSocket, whose ?ticket= came from ConsoleTicket, to
// the Ludus console view. Ludus serves it without the API key, so none is sent: the
// one-time ticket is the check (requireAuth in middleware.go at 2.3.11). The caller checks the login.
func (c *Client) ConsoleView(w http.ResponseWriter, r *http.Request) {
	l, err := c.ready(r.Context())
	if err != nil {
		http.Error(w, "Ludus cannot be reached", http.StatusBadGateway) // err is for Admins
		return
	}
	l.console.ServeHTTP(w, r)
}

// Logs returns the deploy log after line cursor and the cursor to pass next.
// Ludus answers the last partial line again when nothing is new (log_operations.go at 2.3.11).
func (c *Client) Logs(ctx context.Context, userID, rangeID string, cursor int) (string, int, error) {
	var out struct {
		Result string `json:"result"`
		Cursor int    `json:"cursor"`
	}
	err := c.get(ctx, "/range/logs"+rangeQuery(userID, rangeID)+"&cursor="+strconv.Itoa(cursor), &out)
	return out.Result, out.Cursor, err
}

// Assign grants userID access to the Range. The router must be up or never deployed yet (409 otherwise). Ludus saves
// the user at its start, and once more when it fails, which can be many seconds later: only other changes wait for that.
func (c *Client) Assign(ctx context.Context, userID, rangeID string) error {
	return c.alone(ctx, saves, func(ctx context.Context) error {
		return c.Do(ctx, http.MethodPost, "/ranges/assign/"+url.PathEscape(userID)+"/"+url.PathEscape(rangeID), "", nil, nil)
	}, "", userID)
}

// Revoke removes userID's access to the Range. Like Assign, it needs the router up, or no router at all: then it takes a
// second. Ludus saves the user as it does for Assign.
func (c *Client) Revoke(ctx context.Context, userID, rangeID string) error {
	return c.alone(ctx, saves, func(ctx context.Context) error {
		return c.Do(ctx, http.MethodDelete, "/ranges/revoke/"+url.PathEscape(userID)+"/"+url.PathEscape(rangeID), "", nil, nil)
	}, "", userID)
}

// ErrNotSent means the client failed before writing the request.
var ErrNotSent = errors.New("the call to Ludus was not sent")

// RemoveVMs removes every VM of the Range and keeps the Range, whose state is DESTROYING meanwhile and DESTROYED after.
// Ludus answers once it is done and can outlast the client timeout; it carries on regardless (DeleteRangeVMs in
// api_range_management.go at 2.3.11). Sending it again does no harm.
func (c *Client) RemoveVMs(ctx context.Context, userID, rangeID string) error {
	return c.once(ctx, http.MethodDelete, "/range/"+url.PathEscape(rangeID)+"/vms"+rangeQuery(userID, rangeID), "", nil)
}

// DeleteRange removes the Range, and VMs that are still there. Ludus deletes synchronously and
// can outlast the client timeout; it carries on regardless, so callers poll GetRange. Nothing else saves the owner
// meanwhile, and nobody in with: whoever else still has access to the Range, "" being the key's own user.
func (c *Client) DeleteRange(ctx context.Context, userID, rangeID string, with ...string) error {
	return c.alone(ctx, 0, func(ctx context.Context) error {
		return c.once(ctx, http.MethodDelete, "/range"+rangeQuery(userID, rangeID)+"&force=true", "", nil)
	}, append(with, userID)...)
}

// once sends a call that must not be repeated blindly: a failure before it was written is ErrNotSent.
func (c *Client) once(ctx context.Context, method, path, contentType string, body io.Reader) error {
	var sent atomic.Bool
	trace := &httptrace.ClientTrace{WroteHeaders: func() { sent.Store(true) }}
	err := c.Do(httptrace.WithClientTrace(ctx, trace), method, path, contentType, body, nil)
	if err != nil && !sent.Load() {
		return fmt.Errorf("%w: %w", ErrNotSent, err)
	}
	return err
}

// Uncertain reports whether err, of a call sent with once, leaves open what Ludus did: it gave no answer, or a proxy
// in front of it answered while Ludus may carry on.
func Uncertain(err error) bool {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Status == http.StatusBadGateway || se.Status == http.StatusServiceUnavailable || se.Status == http.StatusGatewayTimeout
	}
	return err != nil && !errors.Is(err, ErrNotSent)
}

func rangeQuery(userID, rangeID string) string {
	q := url.Values{"userID": {userID}}
	if rangeID != "" {
		q.Set("rangeID", rangeID)
	}
	return "?" + q.Encode()
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	return c.Do(ctx, http.MethodGet, path, "", nil, out)
}

// Fingerprint is the SHA-256 of a certificate in the colon-separated form openssl prints.
func Fingerprint(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	h := strings.ToUpper(hex.EncodeToString(sum[:]))
	parts := make([]string, 0, len(sum))
	for i := 0; i < len(h); i += 2 {
		parts = append(parts, h[i:i+2])
	}
	return strings.Join(parts, ":")
}

func bareHex(fp string) string {
	return strings.ToLower(strings.NewReplacer(":", "", " ", "").Replace(strings.TrimSpace(fp)))
}

// Older reports whether version (such as 2.3.10+abc) is before MinVersion.
func Older(version string) bool {
	v, m := versionParts(version), versionParts(MinVersion)
	return slices.Compare(v[:], m[:]) < 0
}

func versionParts(v string) [3]int {
	v, _, _ = strings.Cut(strings.TrimPrefix(v, "v"), "+")
	v, _, _ = strings.Cut(v, "-")
	var n [3]int
	for i, s := range strings.SplitN(v, ".", 3) {
		n[i], _ = strconv.Atoi(s)
	}
	return n
}
