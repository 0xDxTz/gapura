package template

import "os"

const nonBlocking = 0 // there are no FIFOs in a directory

func chownLike(func(uid, gid int) error, os.FileInfo) error { return nil }
