package main

import (
	"flag"

	"numen/internal/core/sandbox"
)

func automationCmd(args []string) error {
	if len(args) == 0 || args[0] != "apply" {
		return flag.ErrHelp
	}
	fs := flag.NewFlagSet("automation apply", flag.ContinueOnError)
	sourceTrace := fs.String("source-trace", "", "source trace id")
	user := fs.String("user", "", "user id")
	session := fs.String("session", "", "session id")
	role := fs.String("role", "default", "role id")
	memoryWrites := fs.String("memory-writes", "[]", "memory writes json array")
	skillWrites := fs.String("skill-writes", "[]", "skill writes json array")
	storeMode := fs.String("store", "file", "memory|file|shared")
	dbURL := addDBURLFlag(fs)
	dataDir := fs.String("data-dir", ".numen-data", "data dir for file store")
	governancePath := fs.String("governance", "", "governance config json")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if *sourceTrace == "" || *user == "" || *session == "" {
		return flag.ErrHelp
	}
	cfg := defaultAppConfig(*storeMode, *dataDir, sandbox.DefaultPolicy("."), *dbURL)
	if *governancePath != "" {
		gc, err := loadGovernanceConfig(*governancePath, ".")
		if err != nil {
			return err
		}
		cfg.Governance = gc
	}
	a, err := buildApp(cfg)
	if err != nil {
		return err
	}
	cliApp(a).AutomationApply(*sourceTrace, *user, *session, *role, *memoryWrites, *skillWrites)
	return nil
}
