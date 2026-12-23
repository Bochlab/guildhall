package identity

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Bochlab/guildhall/internal/db"
)

// SetupCommand is how an operator shows or replaces the setup token on the host. In a container it runs inside, as
// /guildhall; how to get there is on the install page of each way to run Guildhall.
const SetupCommand = "guildhall setup-token"

// SetupFileName is the setup file's name in the data dir.
const SetupFileName = "setup-token"

// ErrNoSetupToken: no account exists, but no usable setup file is waiting (it was deleted, or others could read it).
var ErrNoSetupToken = errors.New("no setup token is waiting; on the Guildhall host (or in its container) run: " + SetupCommand)

var (
	errBadSetupFile     = errors.New("the setup file holds no token")
	errExposedSetupFile = errors.New("the setup file is not private (mode 0600)")
)

// setupTokenShape is what rand.Text makes: 26 base32 characters.
var setupTokenShape = regexp.MustCompile(`^[A-Z2-7]{26}$`)

// UseSetupFile is the first-Admin setup file, kept at path (in the data dir), at start. While no account exists it
// keeps the token the file holds, so a restart changes nothing, or writes a new one (0600) when there is none; it
// returns true then. A file others may read, or a directory Guildhall cannot write (so setup could not remove the spent
// file), fails the start naming the path; the token is never printed. Once an account exists it removes a file left
// behind and returns false. The operator reads the token on the host (SetupCommand).
func (id *Identity) UseSetupFile(ctx context.Context, path string, log *slog.Logger) (bool, error) {
	id.mu.Lock()
	defer id.mu.Unlock()
	id.setupFile = path
	_, err := setupToken(ctx, id.pool, path, false)
	if errors.Is(err, ErrSetupDone) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	// Never the token itself: it stays in its file.
	log.Warn("no accounts yet: open the setup page; show its one-time setup token on this host (or in this container) with: " + SetupCommand)
	return true, nil
}

// SetupTokenCommand is guildhall setup-token [--rotate]: it prints the first-Admin setup token waiting in the setup file
// at path, making one when the file is missing, or replaces it with --rotate; the running Guildhall takes the new one at
// once. Once an Admin exists it says so and returns 1; 2 for bad arguments. dbURL is as db.Open takes it.
func SetupTokenCommand(ctx context.Context, args []string, dbURL, path string, stdout, stderr io.Writer) int {
	rotate := len(args) == 1 && args[0] == "--rotate"
	if len(args) > 1 || len(args) == 1 && !rotate {
		fmt.Fprintln(stderr, "usage: guildhall setup-token [--rotate]")
		return 2
	}
	pool, err := db.Open(ctx, dbURL, filepath.Dir(path))
	if err != nil {
		fmt.Fprintln(stderr, "guildhall setup-token:", err)
		return 1
	}
	defer pool.Close()
	token, err := SetupToken(ctx, pool, path, rotate)
	if errors.Is(err, ErrSetupDone) {
		fmt.Fprintln(stderr, "guildhall setup-token: setup is done: an account exists, so no setup token is waiting. Sign in as an Admin.")
		return 1
	} else if err != nil {
		fmt.Fprintln(stderr, "guildhall setup-token:", err)
		return 1
	}
	fmt.Fprintln(stdout, token)
	return 0
}

// SetupToken is the command an operator runs on the host (guildhall setup-token): the token waiting in the setup file at
// path, made when it is missing, or a new one when rotate. The running server reads the file at each setup, so a
// rotated token works at once and the old one no longer does. ErrSetupDone once an account exists: a file left behind
// is removed then. It takes turns with setup across processes (lockSetup).
func SetupToken(ctx context.Context, pool *db.DB, path string, rotate bool) (string, error) {
	return setupToken(ctx, pool, path, rotate)
}

func setupToken(ctx context.Context, pool *db.DB, path string, rotate bool) (token string, err error) {
	if err := writable(filepath.Dir(path)); err != nil {
		return "", fmt.Errorf("the setup file %s needs a directory Guildhall can write: %w", path, err)
	}
	unlock, err := lockSetup(path)
	if err != nil {
		return "", err
	}
	defer unlock()
	if n, err := db.New(pool).CountPeople(ctx); err != nil {
		return "", err
	} else if n > 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("remove the spent setup file %s: %w", path, err)
		}
		return "", ErrSetupDone
	}
	if !rotate {
		t, err := readSetupFile(path)
		switch {
		case err == nil:
			return t, nil
		case errors.Is(err, errExposedSetupFile):
			return "", fmt.Errorf("%s: %w; replace it with: %s --rotate", path, err, SetupCommand)
		case !errors.Is(err, os.ErrNotExist) && !errors.Is(err, errBadSetupFile):
			return "", fmt.Errorf("read the setup file %s: %w", path, err)
		}
	}
	token = rand.Text()
	if err := writeSetupFile(path, token); err != nil {
		return "", fmt.Errorf("write the setup file %s (the data dir must be writable by Guildhall): %w", path, err)
	}
	return token, nil
}

// lockSetup lets first-Admin setup and the setup-token command take turns on the setup file at path, also across
// processes: the database is not held while the file is read or written.
func lockSetup(path string) (unlock func(), err error) { return db.LockFile(path+".lock", true) }

// writable checks Guildhall can make and remove a file in dir.
func writable(dir string) error {
	f, err := os.CreateTemp(dir, ".setup-check-*")
	if err != nil {
		return err
	}
	f.Close()
	return os.Remove(f.Name())
}

func readSetupFile(path string) (string, error) {
	if path == "" {
		return "", os.ErrNotExist
	}
	fi, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || fi.Mode().Perm() != 0o600 {
		return "", errExposedSetupFile
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	t := strings.TrimSpace(string(b))
	if !setupTokenShape.MatchString(t) {
		return "", errBadSetupFile
	}
	return t, nil
}

// writeSetupFile replaces the file at once (a rename), so a setup reads the old token or the new one, never part.
func writeSetupFile(path, token string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".setup-token-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.WriteString(token + "\n"); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
