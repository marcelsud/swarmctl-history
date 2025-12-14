package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/marcelsud/swarmctl-history/internal/db"
	"github.com/spf13/cobra"
)

const dbPath = "/data/history.db"

var rootCmd = &cobra.Command{
	Use:   "history",
	Short: "Manage deploy history for swarmctl",
}

var recordCmd = &cobra.Command{
	Use:   "record",
	Short: "Record a new deploy",
	RunE:  runRecord,
}

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List deploy history",
	RunE:  runList,
}

var getCmd = &cobra.Command{
	Use:   "get",
	Short: "Get a specific deploy",
	RunE:  runGet,
}

var (
	stackName   string
	composeFile string
	imagesJSON  string
	commitHash  string
	notes       string
	limit       int
	offset      int
	format      string
)

func init() {
	// record flags
	recordCmd.Flags().StringVar(&stackName, "stack", "", "Stack name")
	recordCmd.Flags().StringVar(&composeFile, "compose-file", "", "Path to compose file")
	recordCmd.Flags().StringVar(&imagesJSON, "images", "{}", "Images JSON")
	recordCmd.Flags().StringVar(&commitHash, "commit", "", "Git commit hash")
	recordCmd.Flags().StringVar(&notes, "notes", "", "Deploy notes")
	recordCmd.MarkFlagRequired("stack")
	recordCmd.MarkFlagRequired("compose-file")

	// list flags
	listCmd.Flags().StringVar(&stackName, "stack", "", "Stack name")
	listCmd.Flags().IntVar(&limit, "limit", 10, "Number of records to return")
	listCmd.Flags().StringVar(&format, "format", "text", "Output format (text, json)")
	listCmd.MarkFlagRequired("stack")

	// get flags
	getCmd.Flags().StringVar(&stackName, "stack", "", "Stack name")
	getCmd.Flags().IntVar(&offset, "offset", 0, "Offset from most recent (0 = current, -1 = previous)")
	getCmd.Flags().StringVar(&format, "format", "text", "Output format (text, json)")
	getCmd.MarkFlagRequired("stack")

	rootCmd.AddCommand(recordCmd)
	rootCmd.AddCommand(listCmd)
	rootCmd.AddCommand(getCmd)
}

func main() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func runRecord(cmd *cobra.Command, args []string) error {
	// Read compose file
	content, err := os.ReadFile(composeFile)
	if err != nil {
		return fmt.Errorf("failed to read compose file: %w", err)
	}

	// Parse images
	var images map[string]string
	if err := json.Unmarshal([]byte(imagesJSON), &images); err != nil {
		images = make(map[string]string)
	}

	// Open database
	database, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer database.Close()

	// Record deploy
	if err := database.Record(stackName, string(content), images, commitHash, notes); err != nil {
		return err
	}

	fmt.Printf("Recorded deploy for stack %s\n", stackName)
	return nil
}

func runList(cmd *cobra.Command, args []string) error {
	database, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer database.Close()

	records, err := database.List(stackName, limit)
	if err != nil {
		return err
	}

	if format == "json" {
		data, err := json.Marshal(records)
		if err != nil {
			return err
		}
		fmt.Println(string(data))
	} else {
		if len(records) == 0 {
			fmt.Println("No deploys found")
			return nil
		}
		fmt.Printf("Deploy history for %s:\n\n", stackName)
		for _, r := range records {
			fmt.Printf("  #%d - %s\n", r.ID, r.DeployedAt.Format("2006-01-02 15:04:05"))
			if len(r.Images) > 0 {
				fmt.Printf("      Images: ")
				first := true
				for svc, img := range r.Images {
					if !first {
						fmt.Printf(", ")
					}
					fmt.Printf("%s=%s", svc, img)
					first = false
				}
				fmt.Println()
			}
			if r.CommitHash != "" {
				fmt.Printf("      Commit: %s\n", r.CommitHash)
			}
		}
	}

	return nil
}

func runGet(cmd *cobra.Command, args []string) error {
	database, err := db.Open(dbPath)
	if err != nil {
		return err
	}
	defer database.Close()

	record, err := database.Get(stackName, offset)
	if err != nil {
		return err
	}

	if format == "json" {
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		fmt.Println(string(data))
	} else {
		fmt.Printf("Deploy #%d for %s\n", record.ID, record.StackName)
		fmt.Printf("  Deployed at: %s\n", record.DeployedAt.Format("2006-01-02 15:04:05"))
		if len(record.Images) > 0 {
			fmt.Printf("  Images:\n")
			for svc, img := range record.Images {
				fmt.Printf("    %s: %s\n", svc, img)
			}
		}
		if record.CommitHash != "" {
			fmt.Printf("  Commit: %s\n", record.CommitHash)
		}
		fmt.Printf("\n--- Compose Content ---\n%s\n", record.ComposeContent)
	}

	return nil
}
