// Command devtoken issues short-lived API tokens for local development (Week 4; the Zalo login
// exchange replaces it in Week 5). The private key comes ONLY from DEVTOKEN_PRIVATE_KEY or a
// -key-file outside the repo; it is never printed or committed.
//
//	devtoken -gen-key ~/.villasync/dev.key -kid dev1   # prints "dev1:<pub>" for AUTH_JWT_PUBLIC_KEYS
//	devtoken -key-file ~/.villasync/dev.key -kid dev1 -sub host_1 -hid 1 -role host
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:], os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "devtoken:", err)
		os.Exit(1)
	}
}
