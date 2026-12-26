package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func cacheDir() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}

	dir := filepath.Join(root, "pipec")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}

	info, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}

	if !info.IsDir() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return "", fmt.Errorf("expected private cache directory owned by current user: %s", dir)
	}

	return dir, nil
}

func cacheKey(code []byte) (string, error) {
	h := sha256.New()
	env := exec.Command("go", "env", "-json", "GOVERSION", "GOOS", "GOARCH", "GOAMD64", "GOARM64", "GOFLAGS", "GOEXPERIMENT", "CGO_ENABLED")

	env.Env = append(os.Environ(), "GOWORK=off", "GO111MODULE=off")

	config, err := env.Output()
	if err != nil {
		return "", fmt.Errorf("read Go toolchain configuration: %w", err)
	}

	h.Write(config)

	for _, data := range [][]byte{code, mod, sum} {
		h.Write(data)
	}

	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func cached(code []byte) (string, error) {
	dir, err := cacheDir()
	if err != nil {
		return "", err
	}

	key, err := cacheKey(code)
	if err != nil {
		return "", err
	}

	path := filepath.Join(dir, key)
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0100 != 0 {
		return path, nil
	}

	tmp, err := os.MkdirTemp(dir, "build-")
	if err != nil {
		return "", err
	}

	defer func() { _ = os.RemoveAll(tmp) }()

	exe := filepath.Join(tmp, "run")
	if err = build(code, exe); err != nil {
		return "", err
	}

	return path, os.Rename(exe, path)
}
