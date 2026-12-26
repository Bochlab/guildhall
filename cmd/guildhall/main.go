// Command guildhall runs the Guildhall server. Its commands: check saves a folder of content as drafts, setup-token shows
// the first-Admin token, reset-link lets an Admin back in who forgot the password, backup and restore move an
// installation, healthcheck asks the one that runs here whether it is ready, and version prints the release.
package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Bochlab/guildhall/internal/audit"
	"github.com/Bochlab/guildhall/internal/backup"
	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/certs"
	"github.com/Bochlab/guildhall/internal/check"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/grader"
	"github.com/Bochlab/guildhall/internal/hosting"
	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/lms"
	"github.com/Bochlab/guildhall/internal/lrs"
	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ranges"
	"github.com/Bochlab/guildhall/internal/server"
	"github.com/Bochlab/guildhall/internal/tunnel"
	"github.com/Bochlab/guildhall/web"
)

// version is the release this was built as (-ldflags "-X main.version=v1.2.3").
var version = "dev"

const usage = `usage:
  guildhall                              runs the server, with the settings of its environment
  guildhall setup-token [--rotate]       shows the token that makes the first Admin
  guildhall reset-link <email>           makes a link with which an Admin sets a new password, also while Guildhall runs
  guildhall backup > file                writes a backup, also while Guildhall runs
  guildhall restore < file               puts a backup into an empty installation
  guildhall healthcheck                  asks the Guildhall that runs here whether it is ready
  guildhall check [options] [folder]     saves a folder of content as drafts on a Guildhall, and says what is wrong
  guildhall version
`

func main() {
	if err := takeSettings(); err != nil {
		fmt.Fprintln(os.Stderr, "guildhall: the settings:", err)
		os.Exit(1)
	}
	if len(os.Args) == 1 {
		log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
		limitMemory(log)
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if err := run(ctx, log, certs.Every); err != nil {
			log.Error("Guildhall stopped", "err", err)
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := 0
	switch os.Args[1] {
	case "version":
		fmt.Println(version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	case "setup-token": // the operator, on the host or in the container
		code = identity.SetupTokenCommand(ctx, os.Args[2:], os.Getenv("DATABASE_URL"), setupFile(), os.Stdout, os.Stderr)
	case "reset-link": // the same operator, for an Admin nobody else can let in
		code = identity.ResetLinkCommand(ctx, os.Args[2:], os.Getenv("DATABASE_URL"), envOr("GUILDHALL_DATA_DIR", "/data"), os.Getenv("GUILDHALL_URL"), os.Stdout, os.Stderr)
	case "healthcheck": // the image's: it has no shell or curl
		code = healthcheck(os.Getenv, os.Stdout, os.Stderr)
	case "backup", "restore":
		code = backup.Main(ctx, os.Args[1:], envOr("GUILDHALL_DATA_DIR", "/data"), os.Getenv("DATABASE_URL"), os.Stdin, os.Stdout, os.Stderr)
	case "check": // a client of another Guildhall
		code = check.Main(ctx, os.Args[2:], os.Getenv, os.Stdout, os.Stderr)
	default:
		fmt.Fprintf(os.Stderr, "guildhall: there is no command %q\n%s", os.Args[1], usage)
		code = 2
	}
	stop()
	os.Exit(code)
}

func run(sctx context.Context, log *slog.Logger, certEvery time.Duration) error {
	ctx, stop := context.WithCancelCause(sctx)
	defer stop(nil)

	key, err := secretKey(os.Getenv("GUILDHALL_SESSION_KEY"), envOr("GUILDHALL_DATA_DIR", "/data"), "GUILDHALL_SESSION_KEY", "session.key")
	if err != nil {
		return fmt.Errorf("session key: %w", err)
	}
	pool, err := db.Open(ctx, os.Getenv("DATABASE_URL"), envOr("GUILDHALL_DATA_DIR", "/data"))
	if err != nil {
		return err
	}
	defer pool.Close()
	release, err := pool.Serve(ctx, func() {
		log.Warn("waiting: another Guildhall runs on this database, and one at a time may; this one starts once the other has stopped")
	}, func(err error) { stop(err) })
	if sctx.Err() != nil {
		return nil // told to stop while it waited
	} else if err != nil {
		return err
	}
	defer release()
	if err := pool.Migrate(ctx); err != nil {
		return fmt.Errorf("the database: %w", err)
	}
	id, err := identity.New(ctx, pool, key)
	if err != nil {
		return err
	}
	if _, err := id.UseSetupFile(ctx, setupFile(), log); err != nil {
		return err
	}
	// A fenced clone, such as a backup being tried beside the original: no call to Ludus or the identity provider leaves it,
	// and it runs no job, so nothing it does reaches the live installation's Ranges or people.
	fenced := os.Getenv("GUILDHALL_FENCED") == "true"
	if fenced {
		log.Warn("Guildhall is a fenced clone (GUILDHALL_FENCED=true): it calls no Ludus or identity provider and runs no job; Admins sign in with a password")
	}
	if issuer := os.Getenv("OIDC_ISSUER"); issuer != "" && !fenced {
		if err := id.UseOIDC(identity.OIDCConfig{
			Issuer: issuer, ClientID: os.Getenv("OIDC_CLIENT_ID"), ClientSecret: os.Getenv("OIDC_CLIENT_SECRET"),
			RedirectURL:  strings.TrimSuffix(os.Getenv("GUILDHALL_URL"), "/") + "/api/oidc/callback",
			AllowedGroup: os.Getenv("OIDC_ALLOWED_GROUP"), AllowedDomain: os.Getenv("OIDC_ALLOWED_DOMAIN"),
			AdminGroup: os.Getenv("OIDC_ADMIN_GROUP"),
		}); err != nil {
			return err
		}
	}
	secret, err := secretKey(os.Getenv("GUILDHALL_SECRET_KEY"), envOr("GUILDHALL_DATA_DIR", "/data"), "GUILDHALL_SECRET_KEY", "secret.key")
	if err != nil {
		return fmt.Errorf("key file: %w", err)
	}
	lc, err := ludus.New(ctx, ludus.Config{
		URL:         os.Getenv("LUDUS_URL"),
		APIKey:      os.Getenv("LUDUS_API_KEY"),
		CAFile:      os.Getenv("LUDUS_CA_FILE"),
		Fingerprint: os.Getenv("LUDUS_TLS_FINGERPRINT"),
		Endpoint:    os.Getenv("LUDUS_WIREGUARD_ENDPOINT"),
		Secret:      secret,
		Fenced:      fenced,
	}, pool, log)
	if err != nil {
		return err
	}
	reserved, err := ludus.ParseNetworks(os.Getenv("GUILDHALL_RESERVED_NETWORKS"))
	if err != nil {
		return err
	}
	cat := catalog.New(pool, lc, secret)
	// In the background, for good: Guildhall starts and serves without it.
	way := tunnel.New(lc, log)
	go way.Run(ctx)
	role, err := catalog.Grader(grader.Role)
	if err != nil {
		return err
	}
	launches := lms.New(pool, cat, lms.Config{Secret: secret, Fenced: fenced}, log)
	audits := audit.New(pool, audit.DefaultKeep) // one audit for requests and the Range workers' observations
	rg, err := ranges.New(pool, lc, ranges.Config{Reserved: reserved, Grader: role, Secret: secret,
		Tunnel: way, Results: launches, Audit: audits, Sweeps: append(id.Sweeps(), cat.Sweeps()...)}, log)
	if err != nil {
		return err
	}
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		rg.Stop(stop)
		launches.Stop(stop)
	}()
	playback := server.Playback{Hosting: hosting.New(os.Getenv("GUILDHALL_URL"), os.Getenv("GUILDHALL_DELIVERY_URL"))}
	records := lrs.New(pool, secret, nil, nil, log)
	if !fenced { // a clone sends nothing anywhere
		go records.Run(ctx, 5*time.Second)
	}
	cert, certKey := os.Getenv("GUILDHALL_TLS_CERT"), os.Getenv("GUILDHALL_TLS_KEY")
	if (cert == "") != (certKey == "") {
		return errors.New("set both GUILDHALL_TLS_CERT and GUILDHALL_TLS_KEY, or neither")
	}
	var pair *certs.Pair // nil: a proxy does HTTPS, or nobody
	if cert != "" {
		if pair, err = certs.Open(cert, certKey); err != nil {
			return err
		}
		go pair.Watch(ctx, certEvery, log)
	}
	var delivery http.Handler
	h, err := server.New(id, lc, cat, rg, log, os.Getenv("GUILDHALL_URL"), web.UI, server.WithPlayback(playback),
		server.WithAudit(audits), server.WithDelivery(&delivery), server.WithLRS(records), server.WithLMS(launches), server.WithCertificate(pair))
	if err != nil {
		return err
	}
	if !fenced { // a fenced clone runs no Range job, and installs nothing on Ludus
		rg.Start(ctx)
		launches.Start(ctx)
		go cat.KeepPublishing(ctx, time.Minute, audits, log)
	}
	proxies, err := server.TrustedProxies(os.Getenv("GUILDHALL_TRUSTED_PROXIES"))
	if err != nil {
		return err
	}

	if hst := playback.Hosting; !hst.Ready() {
		log.Error("publisher delivery is blocked", "reason", hst.Reason())
	} else {
		// A listener of its own, with Guildhall's certificate: another port is another origin to a browser.
		ds := server.HTTPServer(envOr("GUILDHALL_DELIVERY_LISTEN", ":"+hosting.Port), delivery, server.Stall)
		if pair != nil {
			ds.TLSConfig = pair.TLS()
		}
		go func() {
			<-ctx.Done()
			ds.Close()
		}()
		go func() {
			log.Info("publisher delivery listening", "addr", ds.Addr, "origin", hst.Origin())
			if err := hst.Serve(ds); !errors.Is(err, http.ErrServerClosed) {
				log.Error("publisher delivery stopped", "err", err)
			}
		}()
	}

	srv := server.HTTPServer(envOr("GUILDHALL_LISTEN", ":8080"), server.Forwarded(h, proxies), server.Stall)
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	log.Info("Guildhall listening", "version", version, "addr", srv.Addr, "tls", pair != nil)
	if pair != nil {
		srv.TLSConfig = pair.TLS()
		err = srv.ListenAndServeTLS("", "")
	} else {
		err = srv.ListenAndServe()
	}
	if !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	if why := context.Cause(ctx); sctx.Err() == nil && !errors.Is(why, context.Canceled) {
		return why // the database is no longer this process's (db.Serve)
	}
	return nil
}

// secretKey returns the environment's value when set, else the key kept in the file name in dataDir, creating it on
// first start.
func secretKey(override, dataDir, variable, name string) ([]byte, error) {
	if override != "" {
		if len(override) < 32 {
			return nil, errors.New(variable + " needs at least 32 characters")
		}
		return []byte(override), nil
	}
	return keyFile(filepath.Join(dataDir, name), 32)
}

// keyFile returns the hex key of at least n bytes kept at path, creating one of n random bytes on first start.
func keyFile(path string, n int) ([]byte, error) {
	if b, err := os.ReadFile(path); err == nil {
		key, err := hex.DecodeString(string(b))
		if err == nil && len(key) < n {
			err = errors.New(path + " is too short; delete it to make a new one")
		}
		return key, err
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key := make([]byte, n)
	rand.Read(key)
	// O_EXCL: never overwrite a key another start already wrote.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if _, err := f.WriteString(hex.EncodeToString(key)); err != nil {
		return nil, err
	}
	return key, f.Close()
}

// setupFile is the one-use first-Admin setup file, in the data dir.
func setupFile() string {
	return filepath.Join(envOr("GUILDHALL_DATA_DIR", "/data"), identity.SetupFileName)
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// healthcheck asks this container's own Guildhall for /api/ready (readiness: its database answers), on the address and scheme it serves (GUILDHALL_LISTEN,
// HTTPS when GUILDHALL_TLS_CERT is set), within 3 seconds. It prints the answer and returns 0 for a 200, else 1. It
// asks loopback, so it skips certificate checks: the certificate is for the host's name, not 127.0.0.1.
func healthcheck(getenv func(string) string, stdout, stderr io.Writer) int {
	addr := cmp.Or(getenv("GUILDHALL_LISTEN"), ":8080")
	if strings.HasPrefix(addr, ":") {
		addr = "127.0.0.1" + addr
	}
	scheme := "http"
	if getenv("GUILDHALL_TLS_CERT") != "" {
		scheme = "https"
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	resp, err := client.Get(scheme + "://" + addr + "/api/ready")
	if err != nil {
		fmt.Fprintln(stderr, "guildhall healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(stderr, "guildhall healthcheck: %s\n", resp.Status)
		return 1
	}
	stdout.Write(body)
	return 0
}
