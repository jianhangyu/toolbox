package vault

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/spf13/cobra"
)

var VaultCmd = &cobra.Command{
	Use:          "vault",
	Short:        "Manage secrets in HashiCorp Vault",
	Long:         "Interact with HashiCorp Vault using the official vault CLI. Example: toolbox vault list secret/app/prod",
	SilenceUsage: true,
}

var listCmd = &cobra.Command{
	Use:   "list <path>",
	Short: "Recursively list all secrets and their key=value values",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		listSecretsRecursive(args[0], "")
	},
}

// --- recursive listing function ---
func listSecretsRecursive(path, prefix string) {
	validateVaultAvailability()
	validateVaultToken()

	if strings.Contains(path, "/data/") {
		error("Do not include 'data/' in KV v2 paths. Use paths like: secret/myapp")
	}

	// List keys at current path
	cmd := exec.Command("vault", "kv", "list", "-format=json", path)
	output, err := cmd.CombinedOutput()
	if err != nil {
		fmt.Printf("⚠️ Could not list path %s: %s\n", path, string(output))
		return
	}

	var keys []string
	if err := json.Unmarshal(output, &keys); err != nil {
		fmt.Printf("⚠️ Could not parse keys at path %s: %s\n", path, string(output))
		return
	}

	for _, key := range keys {
		fullPath := path + "/" + strings.TrimSuffix(key, "/")
		displayName := prefix + key

		if strings.HasSuffix(key, "/") {
			// Folder → recurse
			listSecretsRecursive(fullPath, displayName+"/")
		} else {
			// Pre-check metadata
			cmdMeta := exec.Command("vault", "kv", "metadata", "get", "-format=json", fullPath)
			metaOut, err := cmdMeta.CombinedOutput()
			if err != nil {
				fmt.Printf("⚠️ Could not read metadata for %s: %s\n", fullPath, string(metaOut))
				continue
			}

			var meta struct {
				Data struct {
					CurrentVersion int `json:"current_version"`
				} `json:"data"`
			}
			if err := json.Unmarshal(metaOut, &meta); err != nil {
				fmt.Printf("⚠️ Could not parse metadata for %s: %s\n", fullPath, string(metaOut))
				continue
			}

			if meta.Data.CurrentVersion == 0 {
				fmt.Printf("⚠️ Secret %s exists but has no data, skipping.\n", fullPath)
				continue
			}

			// Read secret
			cmdGet := exec.Command("vault", "kv", "get", "-format=json", fullPath)
			out, err := cmdGet.CombinedOutput()
			if err != nil {
				fmt.Printf("⚠️ Could not read secret %s: %s\n", fullPath, string(out))
				continue
			}

			var secret struct {
				Data struct {
					Data map[string]interface{} `json:"data"`
				} `json:"data"`
			}
			if err := json.Unmarshal(out, &secret); err != nil {
				fmt.Printf("⚠️ Could not parse secret %s: %s\n", fullPath, string(out))
				continue
			}

			// Print key=value pairs
			fmt.Printf("🔑 %s:\n", displayName)
			for k, v := range secret.Data.Data {
				fmt.Printf("  %s=%v\n", k, v)
			}
			fmt.Println()
		}
	}
}

// --- vault availability and token checks ---
func validateVaultAvailability() {
	if err := exec.Command("vault", "--version").Run(); err != nil {
		error("vault CLI is not installed or not in PATH. Please install Vault.")
	}
}

func validateVaultToken() {
	token := os.Getenv("VAULT_TOKEN")
	if token == "" {
		error("VAULT_TOKEN environment variable is not set. Please authenticate first.")
	}
}

// --- add command to VaultCmd ---
func init() {
	VaultCmd.AddCommand(listCmd)
	// VaultCmd.AddCommand(getCmd)
	// VaultCmd.AddCommand(writeCmd)
	// VaultCmd.AddCommand(deleteCmd)
}

func error(msg string) {
	fmt.Fprintf(os.Stderr, "❌ Error: %s\n", msg)
	os.Exit(1)
}