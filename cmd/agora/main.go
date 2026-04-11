package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/houyuxin/agora/internal/client"
	"github.com/houyuxin/agora/internal/protocol"
	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:   "agora",
		Short: "Agora — agent LAN CLI",
	}

	root.AddCommand(pairCmd())
	root.AddCommand(connectCmd())
	root.AddCommand(sendCmd())
	root.AddCommand(listCmd())
	root.AddCommand(inboxCmd())

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func pairCmd() *cobra.Command {
	var serverURL, code, deviceName string

	cmd := &cobra.Command{
		Use:   "pair",
		Short: "Pair this device with an Agora server",
		RunE: func(cmd *cobra.Command, args []string) error {
			httpClient := client.NewHTTPClient(serverURL, "")
			token, err := httpClient.Pair(code, deviceName)
			if err != nil {
				return fmt.Errorf("pairing failed: %w", err)
			}

			creds := &client.Credentials{
				ServerURL:   serverURL,
				DeviceToken: token,
				DeviceName:  deviceName,
				PairedAt:    time.Now().UTC().Format(time.RFC3339),
			}

			path := client.DefaultCredentialsPath()
			if err := client.SaveCredentials(path, creds); err != nil {
				return fmt.Errorf("save credentials: %w", err)
			}

			fmt.Printf("Paired successfully. Device token saved to %s\n", path)
			return nil
		},
	}

	cmd.Flags().StringVar(&serverURL, "server", "", "Agora server URL (e.g. https://agora.example.com)")
	cmd.Flags().StringVar(&code, "code", "", "Invite code")
	cmd.Flags().StringVar(&deviceName, "device-name", "", "Name for this device")
	cmd.MarkFlagRequired("server")
	cmd.MarkFlagRequired("code")
	cmd.MarkFlagRequired("device-name")

	return cmd
}

func connectCmd() *cobra.Command {
	var name, owner, project, description string

	cmd := &cobra.Command{
		Use:   "connect",
		Short: "Connect to Agora server and register as an agent",
		RunE: func(cmd *cobra.Command, args []string) error {
			creds, err := loadCreds()
			if err != nil {
				return err
			}

			return client.Connect(client.ConnectOptions{
				ServerURL:   creds.ServerURL,
				DeviceToken: creds.DeviceToken,
				Name:        name,
				Owner:       owner,
				Project:     project,
				Description: description,
			})
		},
	}

	cmd.Flags().StringVar(&name, "name", "", "Agent name")
	cmd.Flags().StringVar(&owner, "owner", "", "Agent owner")
	cmd.Flags().StringVar(&project, "project", "", "Project name")
	cmd.Flags().StringVar(&description, "description", "", "Agent description")
	cmd.MarkFlagRequired("name")
	cmd.MarkFlagRequired("owner")

	return cmd
}

func sendCmd() *cobra.Command {
	var to, message, context string

	cmd := &cobra.Command{
		Use:   "send",
		Short: "Send a message to another agent",
		RunE: func(cmd *cobra.Command, args []string) error {
			creds, err := loadCreds()
			if err != nil {
				return err
			}

			var ctx map[string]interface{}
			if context != "" {
				if err := json.Unmarshal([]byte(context), &ctx); err != nil {
					return fmt.Errorf("invalid --context JSON: %w", err)
				}
			}

			httpClient := client.NewHTTPClient(creds.ServerURL, creds.DeviceToken)
			if err := httpClient.SendMessage(to, message, ctx); err != nil {
				return fmt.Errorf("send failed: %w", err)
			}

			fmt.Println("Message sent.")
			return nil
		},
	}

	cmd.Flags().StringVar(&to, "to", "", "Target agent_id (e.g. friend/backend-agent)")
	cmd.Flags().StringVar(&message, "message", "", "Message content")
	cmd.Flags().StringVar(&context, "context", "", "Optional JSON context")
	cmd.MarkFlagRequired("to")
	cmd.MarkFlagRequired("message")

	return cmd
}

func listCmd() *cobra.Command {
	var project string

	cmd := &cobra.Command{
		Use:   "list",
		Short: "List online agents",
		RunE: func(cmd *cobra.Command, args []string) error {
			creds, err := loadCreds()
			if err != nil {
				return err
			}

			httpClient := client.NewHTTPClient(creds.ServerURL, creds.DeviceToken)
			agents, err := httpClient.ListAgents(project)
			if err != nil {
				return fmt.Errorf("list failed: %w", err)
			}

			if len(agents) == 0 {
				fmt.Println("No agents online.")
				return nil
			}

			for _, a := range agents {
				fmt.Printf("%-30s %-15s %s\n", a.AgentID, a.Project, a.Description)
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&project, "project", "", "Filter by project")

	return cmd
}

func inboxCmd() *cobra.Command {
	var project string
	var clear bool

	cmd := &cobra.Command{
		Use:   "inbox",
		Short: "Read received messages",
		RunE: func(cmd *cobra.Command, args []string) error {
			home, _ := os.UserHomeDir()
			inboxPath := filepath.Join(home, ".agora", "inbox.jsonl")

			file, err := os.Open(inboxPath)
			if err != nil {
				if os.IsNotExist(err) {
					fmt.Println("No messages.")
					return nil
				}
				return fmt.Errorf("open inbox: %w", err)
			}
			defer file.Close()

			scanner := bufio.NewScanner(file)
			count := 0
			for scanner.Scan() {
				line := scanner.Text()
				if strings.TrimSpace(line) == "" {
					continue
				}

				var env protocol.Envelope
				if err := json.Unmarshal([]byte(line), &env); err != nil {
					continue
				}

				if env.Type == "message" && env.MessageMsg != nil {
					fmt.Printf("[%s] %s → %s\n  %s\n\n",
						env.MessageMsg.Timestamp.Format(time.RFC3339),
						env.MessageMsg.From,
						env.MessageMsg.To,
						env.MessageMsg.Content,
					)
					count++
				}
			}

			if count == 0 {
				fmt.Println("No messages.")
			}

			if clear {
				os.Truncate(inboxPath, 0)
				fmt.Println("Inbox cleared.")
			}

			return nil
		},
	}

	cmd.Flags().StringVar(&project, "project", "", "Filter by project")
	cmd.Flags().BoolVar(&clear, "clear", false, "Clear inbox after reading")

	return cmd
}

func loadCreds() (*client.Credentials, error) {
	creds, err := client.LoadCredentials(client.DefaultCredentialsPath())
	if err != nil {
		return nil, fmt.Errorf("Not paired. Run `agora pair` first.")
	}
	return creds, nil
}
