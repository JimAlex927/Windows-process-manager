package cli

import (
	"fmt"

	"github.com/spf13/cobra"
	"wpm/internal/config"
)

var daemonCmd = &cobra.Command{
	Use:   "daemon",
	Short: "Manage the wpm daemon",
}

var daemonStartCmd = &cobra.Command{
	Use:   "start",
	Short: "Start the wpm daemon",
	RunE:  runDaemonStart, // implemented per-platform
}

var daemonStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Check daemon status",
	RunE:  runDaemonStatus,
}

var daemonStopCmd = &cobra.Command{
	Use:   "stop",
	Short: "Stop the wpm daemon and managed processes",
	RunE:  runDaemonStop,
}

func init() {
	daemonCmd.AddCommand(daemonStartCmd)
	daemonCmd.AddCommand(daemonStatusCmd)
	daemonCmd.AddCommand(daemonStopCmd)
}

func runDaemonStatus(_ *cobra.Command, _ []string) error {
	if isDaemonRunning() {
		fmt.Println("daemon is running")
		printDaemonGUI()
	} else {
		fmt.Println("daemon is not running")
	}
	return nil
}

func runDaemonStop(_ *cobra.Command, _ []string) error {
	if !isDaemonRunning() {
		fmt.Println("daemon is not running")
		return nil
	}
	resp, err := doRequest("POST", "/api/shutdown", nil)
	if err != nil {
		return err
	}
	if !resp.Success {
		return fmt.Errorf("%s", resp.Message)
	}
	fmt.Println("daemon stopping")
	return nil
}

func printDaemonGUI() {
	fmt.Printf("GUI: http://%s\n", config.DaemonAddr)
}
