package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/houyuxin/agora/internal/server"
	"github.com/spf13/cobra"
)

func main() {
	root := &cobra.Command{
		Use:   "agora-server",
		Short: "Agora — agent LAN server",
	}

	root.AddCommand(startCmd())
	root.AddCommand(inviteCmd())
	root.AddCommand(devicesCmd())

	if err := root.Execute(); err != nil {
		os.Exit(1)
	}
}

func startCmd() *cobra.Command {
	var port int
	var host string

	cmd := &cobra.Command{
		Use:   "start",
		Short: "Start the Agora server",
		RunE: func(cmd *cobra.Command, args []string) error {
			auth := server.NewAuth()
			hub := server.NewHub(auth, server.NewOfflineStore())
			srv := server.NewServer(hub, auth)

			addr := fmt.Sprintf("%s:%d", host, port)
			return srv.ListenAndServe(addr)
		},
	}

	cmd.Flags().IntVar(&port, "port", 8080, "Port to listen on")
	cmd.Flags().StringVar(&host, "host", "0.0.0.0", "Host to bind to")

	return cmd
}

func inviteCmd() *cobra.Command {
	var adminURL string

	cmd := &cobra.Command{
		Use:   "invite",
		Short: "Manage invite codes",
	}

	createCmd := &cobra.Command{
		Use:   "create",
		Short: "Create a new invite code",
		RunE: func(cmd *cobra.Command, args []string) error {
			resp, err := http.Post(adminURL+"/admin/invite", "application/json", nil)
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			defer resp.Body.Close()

			var result map[string]string
			json.NewDecoder(resp.Body).Decode(&result)
			fmt.Println(result["invite_code"])
			return nil
		},
	}

	createCmd.Flags().StringVar(&adminURL, "admin-url", "http://localhost:8080", "Admin URL of running server")
	cmd.AddCommand(createCmd)

	return cmd
}

func devicesCmd() *cobra.Command {
	var adminURL string

	cmd := &cobra.Command{
		Use:   "devices",
		Short: "Manage registered devices",
	}

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List all registered devices",
		RunE: func(cmd *cobra.Command, args []string) error {
			req, _ := http.NewRequest("GET", adminURL+"/admin/devices", nil)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			defer resp.Body.Close()

			var result struct {
				Devices []struct {
					Token    string `json:"Token"`
					Name     string `json:"Name"`
					PairedAt string `json:"PairedAt"`
				} `json:"devices"`
			}
			json.NewDecoder(resp.Body).Decode(&result)

			if len(result.Devices) == 0 {
				fmt.Println("No devices registered.")
				return nil
			}

			for _, d := range result.Devices {
				fmt.Printf("%-20s %s\n", d.Name, d.Token[:20]+"...")
			}
			return nil
		},
	}

	revokeCmd := &cobra.Command{
		Use:   "revoke [token]",
		Short: "Revoke a device token",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			body := fmt.Sprintf(`{"token":"%s"}`, args[0])
			req, _ := http.NewRequest("DELETE", adminURL+"/admin/devices", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				return fmt.Errorf("request: %w", err)
			}
			defer resp.Body.Close()

			fmt.Println("Device revoked.")
			return nil
		},
	}

	listCmd.Flags().StringVar(&adminURL, "admin-url", "http://localhost:8080", "Admin URL of running server")
	revokeCmd.Flags().StringVar(&adminURL, "admin-url", "http://localhost:8080", "Admin URL of running server")

	cmd.AddCommand(listCmd)
	cmd.AddCommand(revokeCmd)

	return cmd
}
