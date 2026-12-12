package cmd

import (
	"encoding/json"
	"fmt"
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
		registeredPrompts, err := client.ListPrompts(cmd.Context())
		if err != nil {
			return err
		}

		bytes, err := json.MarshalIndent(registeredPrompts, "", "  ")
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
		registeredPrompt, err := client.GetPromptRef(cmd.Context(), getPromptArgs.name)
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

func init() {
	rootCmd.AddCommand(promptCmd)
	promptCmd.AddCommand(getPromptCmd)
	promptCmd.AddCommand(listPromptsCmd)
	getPromptCmd.Flags().StringVar(&getPromptArgs.name, "name", "", "Prompt name, optionally as name@alias")
	_ = getPromptCmd.MarkFlagRequired("name")
}
