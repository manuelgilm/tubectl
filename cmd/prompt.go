package cmd

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/manuelgilm/mlflow-go"
	"github.com/spf13/cobra"
)

var getPromptArgs struct {
	name string
}

var promptCmd = &cobra.Command{
	Use:   "prompt",
	Short: "Commands to communicate with the prompt registry",
	Run: func(cmd *cobra.Command, args []string) {
		fmt.Println("prompt called")
	},
}
var listPromptsCmd = &cobra.Command{
	Use:   "list",
	Short: "List available prompts",
	Long:  `It retrieves a list of prompts from the registry`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := loadMlflowClient()
		if err != nil {
			return err
		}
		resp, err := client.Registry.ModelVersions(cmd.Context(), mlflow.ModelVersionSearchRequest{
			Filter: `tag.mlflow.prompt.is_prompt = "true"`,
		})
		if err != nil {
			return err
		}

		bytes, err := json.MarshalIndent(resp.ModelVersions, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(bytes))
		return nil
	},
}
var getPromptCmd = &cobra.Command{
	Use:   "get",
	Short: "Get Prompt from the Registry",
	Long: `It retrieves a prompt from the prompt registry. 
	The prompt registry is implemented with a remote mlflow
	server
	`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := loadMlflowClient()
		if err != nil {
			return err
		}
		registeredPrompt, err := loadPromptRef(cmd.Context(), client, getPromptArgs.name)
		if err != nil {
			return err
		}
		bytes, err := json.MarshalIndent(registeredPrompt, "", "  ")
		if err != nil {
			return err
		}
		fmt.Println(string(bytes))

		return nil
	},
}

// loadPromptRef resolves an MLflow prompt reference (name, name@alias, or
// name/version) into a RegisteredModel, preserving the CLI's JSON shape. The
// alias/version forms wrap the single ModelVersion so callers always get a
// RegisteredModel with LatestVersions.
func loadPromptRef(ctx context.Context, client *mlflow.Client, ref string) (*mlflow.RegisteredModel, error) {
	name, alias, version := mlflow.ParsePromptRef(ref)
	switch {
	case alias != "":
		mv, err := client.Registry.ModelByAlias(ctx, name, alias)
		if err != nil {
			return nil, err
		}
		return &mlflow.RegisteredModel{Name: name, LatestVersions: []mlflow.ModelVersion{*mv}}, nil
	case version != "":
		mv, err := client.Registry.ModelVersion(ctx, name, version)
		if err != nil {
			return nil, err
		}
		return &mlflow.RegisteredModel{Name: name, LatestVersions: []mlflow.ModelVersion{*mv}}, nil
	default:
		return client.Registry.Model(ctx, name)
	}
}

func init() {
	rootCmd.AddCommand(promptCmd)
	promptCmd.AddCommand(getPromptCmd)
	promptCmd.AddCommand(listPromptsCmd)
	getPromptCmd.Flags().StringVar(&getPromptArgs.name, "name", "", "Prompt name, optionally as name@alias")
	_ = getPromptCmd.MarkFlagRequired("name")
}
