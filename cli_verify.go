package main

import (
	"flag"
	"os"

	"modelpanel/internal/verify"
)

func runVerifyCmd(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	var c commonFlags
	registerCommon(fs, &c)
	if err := fs.Parse(args); err != nil {
		return err
	}
	return verify.Run(c.config, c.data, os.Stdout)
}
