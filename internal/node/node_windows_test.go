package node

import "os"

// endFamily kills a shim. The game is in a job object that ends with it.
func endFamily() { os.Exit(1) }
