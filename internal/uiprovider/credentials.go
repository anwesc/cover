package uiprovider

import (
	"errors"
	"strings"
	"unicode"
)

var (
	errCredential = errors.New("系统凭据库操作失败或不可用")
	errID         = errors.New("凭据 ID 无效")
)

func Store(id, key string) error {
	if !validID.MatchString(id) {
		return errID
	}
	if key == "" || strings.IndexFunc(key, unicode.IsControl) >= 0 {
		return errors.New("密钥为空或包含控制字符")
	}
	return store(id, key)
}

func Load(id string) (string, error) {
	if !validID.MatchString(id) {
		return "", errID
	}
	return load(id)
}

func Delete(id string) error {
	if !validID.MatchString(id) {
		return errID
	}
	return deleteCredential(id)
}
