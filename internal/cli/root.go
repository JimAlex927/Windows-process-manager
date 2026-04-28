package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"
	"wpm/internal/config"
	"wpm/internal/model"
)

var rootCmd = &cobra.Command{
	Use:   "wpm",
	Short: "Windows Process Manager",
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.AddCommand(daemonCmd)
	rootCmd.AddCommand(startCmd)
	rootCmd.AddCommand(lsCmd)
	rootCmd.AddCommand(attachCmd)
	rootCmd.AddCommand(logsCmd)
	rootCmd.AddCommand(stopCmd)
	rootCmd.AddCommand(restartCmd)
	rootCmd.AddCommand(removeCmd)
	rootCmd.AddCommand(pruneCmd)
	rootCmd.AddCommand(composeCmd)
}

func apiURL(path string) string {
	return "http://" + config.DaemonAddr + path
}

func isDaemonRunning() bool {
	resp, err := http.Get(apiURL("/api/health"))
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func doRequest(method, path string, body io.Reader) (*model.APIResponse, error) {
	req, err := http.NewRequest(method, apiURL(path), body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("cannot reach daemon at %s — run: wpm daemon start", config.DaemonAddr)
	}
	defer resp.Body.Close()

	var apiResp model.APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("invalid response from daemon")
	}
	return &apiResp, nil
}
