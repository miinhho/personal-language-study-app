//go:build !windows

package main

import "errors"

func backgroundArgs() ([]string, error) {
	return nil, errors.New("-background is only available for the Windows scheduled task")
}
