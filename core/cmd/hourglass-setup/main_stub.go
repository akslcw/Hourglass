//go:build !windows

package main

import "fmt"

func main() {
	fmt.Println("hourglass-setup is a Windows 11 installer (build with GOOS=windows GOARCH=amd64).")
}
