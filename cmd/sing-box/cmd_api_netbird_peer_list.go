package main

import (
	"github.com/spf13/cobra"
)

var commandAPINetBirdPeerList = &cobra.Command{
	Use:   "list",
	Short: "List NetBird peers",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return runAPINetBirdPeerList()
	},
}

func init() {
	commandAPINetBirdPeer.AddCommand(commandAPINetBirdPeerList)
}

func runAPINetBirdPeerList() error {
	endpoint, err := readNetBirdStatus()
	if err != nil {
		return err
	}
	entries := netbirdPeerEntries(endpoint)
	sortableEntries := entries
	if len(sortableEntries) > 0 && sortableEntries[0].self {
		sortableEntries = sortableEntries[1:]
	}
	sortPeerEntries(sortableEntries)
	table := tableWriter{
		header:       []string{"DNS NAME", "IP", "CONNECTION"},
		emptyMessage: "no peers",
	}
	for _, entry := range entries {
		identity := entry.identity()
		table.addRow(
			identity.name(),
			identity.address(),
			formatNetBirdConnection(entry),
		)
	}
	table.flush()
	return nil
}
