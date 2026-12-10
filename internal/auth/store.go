package auth

import (
	"errors"
	"os"
	"path/filepath"
)

const filename = "key.bin"

func Dir() (string, error) {
	if testDir != "" {
		return testDir, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "cachelab"), nil
}

func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, filename), nil
}

func Save(plain []byte) error {
	if len(plain) == 0 {
		return errors.New("empty key")
	}
	return Add("", string(plain))
}

func Load() ([]byte, error) {
	v, err := Open()
	if err != nil {
		return nil, err
	}
	if s := v.Last("api-key"); s != "" {
		return []byte(s), nil
	}
	if s := v.Last("service-account"); s != "" {
		return []byte(s), nil
	}
	return nil, os.ErrNotExist
}

func Clear() error {
	fileMu.Lock()
	defer fileMu.Unlock()
	if kd, err := KeysDir(); err == nil {
		_ = os.RemoveAll(kd)
	}
	p, err := Path()
	if err != nil {
		return err
	}
	err = os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
