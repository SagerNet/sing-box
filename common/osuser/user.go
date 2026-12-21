// Copyright (c) Tailscale Inc & contributors
// SPDX-License-Identifier: BSD-3-Clause

package osuser

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os/exec"
	"os/user"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

func LookupByUsernameWithShell(username string) (u *user.User, shell string, err error) {
	return lookup(username, user.Lookup)
}

type lookupStd func(string) (*user.User, error)

var execGetent = func(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "getent", args...).Output()
}

var execId = func(ctx context.Context, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, "id", args...).CombinedOutput()
}

var getentDoubleDashSupported = sync.OnceValue(probeGetentDoubleDashSupport)

func lookup(usernameOrUID string, std lookupStd) (*user.User, string, error) {
	if runtime.GOOS == "windows" || runtime.GOOS == "js" || runtime.GOARCH == "wasm" || runtime.GOOS == "plan9" {
		var shell string
		if runtime.GOOS == "plan9" {
			shell = "/bin/rc"
			if u, err := user.Current(); err == nil {
				return u, shell, nil
			}
		}
		u, err := std(usernameOrUID)
		return u, shell, err
	}
	return userLookupGetent(usernameOrUID, std)
}

func checkGetentInput(usernameOrUID string) bool {
	maxUid := 32
	if runtime.GOOS == "linux" {
		maxUid = 256
	}
	if len(usernameOrUID) > maxUid || len(usernameOrUID) == 0 {
		return false
	}
	if strings.HasPrefix(usernameOrUID, "-") {
		return false
	}
	for _, r := range usernameOrUID {
		if r < ' ' || r == 0x7f || r == utf8.RuneError {
			return false
		}
	}
	return true
}

// getent exit 2 is treated as not found, though NSS may also report it during
// an outage; that case cannot be distinguished from account deletion.
func userLookupGetent(usernameOrUID string, std lookupStd) (*user.User, string, error) {
	if !checkGetentInput(usernameOrUID) {
		return nil, "", errors.New("invalid username or UID")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	args := []string{"passwd"}
	if getentDoubleDashSupported() {
		args = append(args, "--")
	}
	args = append(args, usernameOrUID)

	out, err := execGetent(ctx, args...)
	if err != nil {
		log.Printf("error calling getent for user %q: %v", usernameOrUID, err)
		return getentFallback(usernameOrUID, std, err)
	}
	u, shell, err := parseGetentUser(out)
	if err != nil {
		log.Printf("getent for user %q returned invalid output %q: %v", usernameOrUID, out, err)
		return getentFallback(usernameOrUID, std, err)
	}
	return u, shell, nil
}

func getentFallback(name string, std lookupStd, getentErr error) (*user.User, string, error) {
	u, err := std(name)
	if err == nil {
		return u, "", nil
	}
	exit, _ := errors.AsType[*exec.ExitError](getentErr)
	if errors.Is(getentErr, exec.ErrNotFound) || (exit != nil && exit.ExitCode() == 2) {
		return nil, "", err
	}
	return nil, "", fmt.Errorf("getent lookup failed: %w (os/user fallback: %v)", getentErr, err)
}

func probeGetentDoubleDashSupport() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	out, err := execGetent(ctx, "passwd", "root")
	if err != nil {
		return false
	}

	outDoubleDash, err := execGetent(ctx, "passwd", "--", "root")
	if err != nil {
		return false
	}

	u, shell, err := parseGetentUser(out)
	if err != nil {
		return false
	}

	uDoubleDash, shellDoubleDash, err := parseGetentUser(outDoubleDash)
	if err != nil {
		return false
	}

	if uDoubleDash.Name != "root" || uDoubleDash.Uid != "0" || uDoubleDash.Gid != "0" {
		return false
	}

	if !reflect.DeepEqual(u, uDoubleDash) || shell != shellDoubleDash {
		return false
	}

	return true
}

func parseGetentUser(out []byte) (*user.User, string, error) {
	// A passwd record is exactly seven colon-separated fields with no escaping
	// (gecos sub-fields are comma-separated), so an eighth field means a stray
	// colon shifted every later field.
	s := strings.TrimSpace(string(out))
	if strings.ContainsRune(s, '\n') {
		return nil, "", errors.New("getent passwd output is not a single line")
	}
	f := strings.SplitN(s, ":", 10)
	if len(f) > 7 {
		return nil, "", fmt.Errorf("getent passwd output has %d fields, want 7", len(f))
	}
	for len(f) < 7 {
		f = append(f, "")
	}
	mandatoryFields := map[int]string{0: "Username", 2: "Uid", 3: "Gid", 5: "HomeDir"}
	for k, v := range mandatoryFields {
		if f[k] == "" {
			return nil, "", fmt.Errorf("missing mandatory field %q", v)
		}
	}
	if !checkParsedGetentField(f[0]) {
		return nil, "", fmt.Errorf("invalid username field %q", f[0])
	}
	if !checkParsedGetentField(f[6]) {
		return nil, "", fmt.Errorf("invalid shell field %q", f[6])
	}
	return &user.User{
		Username: f[0],
		Uid:      f[2],
		Gid:      f[3],
		Name:     f[4],
		HomeDir:  f[5],
	}, f[6], nil
}

func checkParsedGetentField(s string) bool {
	if strings.HasPrefix(s, "-") {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) || r == utf8.RuneError {
			return false
		}
	}
	return true
}
