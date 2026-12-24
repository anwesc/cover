//go:build !windows && !linux

package uiprovider

func store(id, key string) error       { return errCredential }
func load(id string) (string, error)   { return "", errCredential }
func deleteCredential(id string) error { return errCredential }
