package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

func cmdPush(args []string) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		fmt.Print("Usage: castrum push <target>\n\nTargets:\n  web   Push dist/web to the itch.io channel from castrum.toml\n")
		if len(args) == 0 {
			return fmt.Errorf("no push target given")
		}
		return nil
	}
	switch args[0] {
	case "web":
		return pushTarget("web")
	default:
		return fmt.Errorf("unknown push target %q", args[0])
	}
}

// pushTarget uploads dist/<target> to the itch.io channel configured for
// target in castrum.toml, using butler.
func pushTarget(target string) error {
	cfg, err := loadConfig(configPath)
	if err != nil {
		return err
	}
	if err := requireItch(cfg, target); err != nil {
		return err
	}
	dir := filepath.Join("dist", target)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return fmt.Errorf("nothing to push: %s is missing or empty - run `castrum build %s` first", dir, target)
	}
	butler, err := exec.LookPath("butler")
	if err != nil {
		return fmt.Errorf("butler not found on PATH - install from https://itch.io/docs/butler/ and run `butler login` once")
	}

	args := butlerArgs(cfg, target, dir)
	fmt.Printf("Pushing %s to %s/%s:%s\n", dir, cfg.Itch.User, cfg.Itch.Project, cfg.Itch.Channels[target])
	cmd := exec.Command(butler, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("butler push failed (not logged in? run `butler login`): %w", err)
	}
	fmt.Println("Push complete.")
	return nil
}

func butlerArgs(cfg Config, target, dir string) []string {
	return []string{"push", dir, cfg.Itch.User + "/" + cfg.Itch.Project + ":" + cfg.Itch.Channels[target]}
}

func requireItch(cfg Config, target string) error {
	if cfg.Itch.User == "" || cfg.Itch.Project == "" {
		return fmt.Errorf("set [itch] user and project in %s", configPath)
	}
	if cfg.Itch.Channels[target] == "" {
		return fmt.Errorf("no channel for target %q - add it under [itch.channels] in %s (e.g. %s = \"html5\")", target, configPath, target)
	}
	return nil
}
