package main

import (
	"fmt"
	"strconv"
	"os"
)

type Mode int

const (
	ModeDebug Mode = iota
	ModeRelease
)

type Config struct {
	Mode Mode
	ListenAddress string
	TLSCertPath string
	TLSKeyPath string
	PostgresHost string
	PostgresUser string
	PostgresPassword string
	PostgresDatabase string
	PostgresPort uint16
	PostgresDisableSSL bool
}

func ParseEnv() (*Config, error) {
	mode, err := parseMode(os.Getenv("LANDMARK_MODE"))
	if err != nil {
		return nil, err
	}
	listenAddr := os.Getenv("LANDMARK_LISTEN_ADDRESS")
	if listenAddr == "" {
		listenAddr = "127.0.0.1:8080"
	}
	tlsCertPath := os.Getenv("LANDMARK_TLS_CERT_PATH")
	tlsKeyPath := os.Getenv("LANDMARK_TLS_KEY_PATH")

        postgresHost := os.Getenv("LANDMARK_POSTGRES_HOST")
        postgresUser := os.Getenv("LANDMARK_POSTGRES_USER")
        postgresPassword := os.Getenv("LANDMARK_POSTGRES_PASSWORD")
        postgresDatabase := os.Getenv("LANDMARK_POSTGRES_DATABASE")

        postgresPortVar := os.Getenv("LANDMARK_POSTGRES_PORT")
        postgresPort, err := strconv.ParseUint(postgresPortVar, 10, 16)
        if err != nil {
                return nil, fmt.Errorf("LANDMARK_POSTGRES_PORT should be a valid integer")
        }

	postgresDisableSSLVar := os.Getenv("LANDMARK_POSTGRES_DISABLE_SSL")
	postgresDisableSSL := true
	if postgresDisableSSLVar != "" {
		postgresDisableSSL, err = parseBool(postgresDisableSSLVar)
		if err != nil {
			return nil, err
		}
	}

	return &Config {
		Mode: mode,
		ListenAddress: listenAddr,
		TLSCertPath: tlsCertPath,
		TLSKeyPath: tlsKeyPath,
		PostgresHost: postgresHost,
		PostgresUser: postgresUser,
		PostgresPassword: postgresPassword,
		PostgresDatabase: postgresDatabase,
		PostgresPort: uint16(postgresPort),
		PostgresDisableSSL: postgresDisableSSL,
	}, nil
}

func parseMode(s string) (Mode, error) {
	if s == "" {
		return ModeDebug, nil
	}
	var mode Mode
	switch s {
	case "debug":
		mode = ModeDebug
	case "release":
		mode = ModeRelease
	default:
		return mode, fmt.Errorf("LANDMARK_MODE should be one of \"release\" and \"debug\"")
	}
	return mode, nil
}

func parseBool(s string) (bool, error) {
	switch s {
	case "0":
		return false, nil
	case "1":
		return true, nil
	default:
		return false, fmt.Errorf("LANDMARK_POSTGRES_DISABLE_SSL should be either 0 or 1")
	}
}
