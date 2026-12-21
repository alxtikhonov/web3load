package main

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/web3load/web3load/internal/scenario"
)

type validateSummary struct {
	Valid    bool   `json:"valid"`
	Name     string `json:"name"`
	LoadType string `json:"load_type"`
	Wallets  int    `json:"wallets"`
	Steps    int    `json:"steps"`
}

func newValidateCmd() *cobra.Command {
	var jsonOutput bool
	c := &cobra.Command{
		Use:   "validate <scenario.yaml>",
		Short: "Parse and validate a scenario file without connecting to any chain",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := scenario.ParseFile(args[0])
			if err != nil {
				return err
			}
			if jsonOutput {
				payload, err := json.MarshalIndent(validateSummary{
					Valid:    true,
					Name:     s.Info.Name,
					LoadType: s.Load.Type,
					Wallets:  s.Wallets.Count,
					Steps:    len(s.Steps),
				}, "", "  ")
				if err != nil {
					return err
				}
				fmt.Fprintln(cmd.OutOrStdout(), string(payload))
				return nil
			}
			fmt.Fprintf(cmd.OutOrStdout(), "OK: %q is valid (%s load, %d wallets, %d steps)\n",
				s.Info.Name, s.Load.Type, s.Wallets.Count, len(s.Steps))
			return nil
		},
	}
	c.Flags().BoolVar(&jsonOutput, "json", false, "print the validation summary as JSON")
	return c
}
